package e2e_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type p2pE2EUser struct {
	Email string `json:"email"`
	ID    int64  `json:"id"`
}

type p2pE2EPlayer struct {
	Name     string `json:"name"`
	ClubName string `json:"clubName"`
	ID       int64  `json:"id"`
}

type p2pE2ESession struct {
	CompletedAt   *string      `json:"completedAt"`
	Token         string       `json:"token"`
	SessionURL    string       `json:"sessionUrl"`
	Status        string       `json:"status"`
	PricePerToken string       `json:"pricePerToken"`
	TotalAmount   string       `json:"totalAmount"`
	CreatedAt     string       `json:"createdAt"`
	ExpiresAt     string       `json:"expiresAt"`
	Seller        p2pE2EUser   `json:"seller"`
	Buyer         *p2pE2EUser  `json:"buyer"`
	Player        p2pE2EPlayer `json:"player"`
	ID            int64        `json:"id"`
	Quantity      int64        `json:"quantity"`
}

type p2pE2ETrade struct {
	ExecutedAt    string `json:"executedAt"`
	SessionToken  string `json:"sessionToken"`
	PricePerToken string `json:"pricePerToken"`
	TotalAmount   string `json:"totalAmount"`
	TradeID       int64  `json:"tradeId"`
	BuyerID       int64  `json:"buyerId"`
	SellerID      int64  `json:"sellerId"`
	PlayerID      int64  `json:"playerId"`
	Quantity      int64  `json:"quantity"`
}

type p2pE2EPosition struct {
	PlayerID          int64 `json:"playerId"`
	Quantity          int64 `json:"quantity"`
	AvailableQuantity int64 `json:"availableQuantity"`
	ReservedQuantity  int64 `json:"reservedQuantity"`
}

type p2pE2EPortfolio struct {
	AvailableCash string           `json:"availableCash"`
	ReservedCash  string           `json:"reservedCash"`
	Positions     []p2pE2EPosition `json:"positions"`
	UserID        int64            `json:"userId"`
}

// p2pE2EPrepareMarket deja el mercado operativo con los jugadores sembrados,
// que es lo que necesita cualquier oferta P2P para tener inventario real
// detrás.
func p2pE2EPrepareMarket(t *testing.T, stack *stack, howManyPlayers int) []int64 {
	t.Helper()

	stack.ensureSuperuser(t, "admin@nosepudo.test", "superclave-larga")
	players := stack.seedPlayers(t, howManyPlayers)

	if err := stack.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("el arranque del mercado devolvió %v", err)
	}

	return players
}

// p2pE2EBuyFromMarket compra tokens al creador de mercado, que es como el
// vendedor consigue inventario antes de publicar una oferta.
func p2pE2EBuyFromMarket(t *testing.T, stack *stack, token string, playerID, quantity int64) {
	t.Helper()

	status, body := stack.post(t, "/orders/buy", "Bearer "+token, map[string]any{
		"playerId": playerID,
		"quantity": quantity,
	})
	if status != http.StatusCreated {
		t.Fatalf("la compra de %d tokens del jugador %d devolvió %d: %s", quantity, playerID, status, body)
	}

	order := decodeInto[struct {
		Status string `json:"status"`
	}](t, body)
	if order.Status != string(model.StatusFilled) {
		t.Fatalf("la compra de %d tokens del jugador %d quedó en %s, se esperaba FILLED", quantity, playerID, order.Status)
	}
}

func p2pE2EPortfolioOf(t *testing.T, stack *stack, token string, userID int64) p2pE2EPortfolio {
	t.Helper()

	status, body := stack.get(t, fmt.Sprintf("/users/%d/portfolio", userID), "Bearer "+token)
	if status != http.StatusOK {
		t.Fatalf("el patrimonio del usuario %d devolvió %d: %s", userID, status, body)
	}

	return decodeInto[p2pE2EPortfolio](t, body)
}

func p2pE2EPositionOf(t *testing.T, portfolio p2pE2EPortfolio, playerID int64) (p2pE2EPosition, bool) {
	t.Helper()

	for _, position := range portfolio.Positions {
		if position.PlayerID == playerID {
			return position, true
		}
	}

	return p2pE2EPosition{}, false
}

func p2pE2ECreateSession(
	t *testing.T,
	stack *stack,
	token string,
	playerID, quantity int64,
	pricePerToken string,
) p2pE2ESession {
	t.Helper()

	status, body := stack.post(t, "/p2p/sessions", "Bearer "+token, map[string]any{
		"playerId":      playerID,
		"quantity":      quantity,
		"pricePerToken": pricePerToken,
	})
	if status != http.StatusCreated {
		t.Fatalf("la creación de la oferta devolvió %d: %s", status, body)
	}

	return decodeInto[p2pE2ESession](t, body)
}

func p2pE2EGet(t *testing.T, stack *stack, token, sessionToken string) (int, p2pE2ESession) {
	t.Helper()

	status, body := stack.get(t, "/p2p/sessions/"+sessionToken, "Bearer "+token)
	if status != http.StatusOK {
		return status, p2pE2ESession{}
	}

	return status, decodeInto[p2pE2ESession](t, body)
}

func p2pE2EAccept(t *testing.T, stack *stack, token, sessionToken string) (int, p2pE2ETrade) {
	t.Helper()

	status, body := stack.post(t, "/p2p/sessions/"+sessionToken+"/accept", "Bearer "+token, map[string]any{})
	if status != http.StatusOK {
		return status, p2pE2ETrade{}
	}

	return status, decodeInto[p2pE2ETrade](t, body)
}

func p2pE2ETradeCount(t *testing.T, stack *stack, sessionID int64) int {
	t.Helper()

	return stack.countRows(t, `SELECT COUNT(*) FROM market_trades WHERE p2p_session_id = $1`, sessionID)
}

func p2pE2EAssertOfertaPendiente(
	t *testing.T,
	oferta p2pE2ESession,
	sellerID, playerID, quantity int64,
	pricePerToken, totalAmount string,
) {
	t.Helper()

	if oferta.ID == 0 || oferta.Token == "" {
		t.Fatalf("la oferta no trae identificador ni token: %+v", oferta)
	}
	if oferta.Status != string(model.P2PStatusPending) {
		t.Errorf("status = %q, se esperaba PENDING", oferta.Status)
	}
	if oferta.Buyer != nil {
		t.Errorf("buyer = %+v, se esperaba null", oferta.Buyer)
	}
	if oferta.CompletedAt != nil {
		t.Errorf("completedAt = %v, se esperaba null", oferta.CompletedAt)
	}
	if oferta.Seller.ID != sellerID {
		t.Errorf("seller.id = %d, se esperaba %d", oferta.Seller.ID, sellerID)
	}
	if oferta.Player.ID != playerID {
		t.Errorf("player.id = %d, se esperaba %d", oferta.Player.ID, playerID)
	}
	if !strings.Contains(oferta.SessionURL, "?token="+oferta.Token) {
		t.Errorf("sessionUrl = %q, se esperaba que llevara ?token=%s", oferta.SessionURL, oferta.Token)
	}
	if oferta.Quantity != quantity {
		t.Errorf("quantity = %d, se esperaba %d", oferta.Quantity, quantity)
	}
	if oferta.PricePerToken != pricePerToken {
		t.Errorf("pricePerToken = %q, se esperaba %q", oferta.PricePerToken, pricePerToken)
	}
	if oferta.TotalAmount != totalAmount {
		t.Errorf("totalAmount = %q, se esperaba %q", oferta.TotalAmount, totalAmount)
	}
}

func p2pE2EAssertTrade(
	t *testing.T,
	trade p2pE2ETrade,
	sessionToken string,
	buyerID, sellerID, playerID, quantity int64,
	pricePerToken, totalAmount string,
) {
	t.Helper()

	if trade.TradeID == 0 {
		t.Fatal("la operación no trae identificador")
	}
	if trade.SessionToken != sessionToken {
		t.Errorf("sessionToken = %q, se esperaba %q", trade.SessionToken, sessionToken)
	}
	if trade.BuyerID != buyerID || trade.SellerID != sellerID {
		t.Errorf("las partes son %d/%d, se esperaban %d/%d", trade.BuyerID, trade.SellerID, buyerID, sellerID)
	}
	if trade.PlayerID != playerID {
		t.Errorf("playerId = %d, se esperaba %d", trade.PlayerID, playerID)
	}
	if trade.Quantity != quantity {
		t.Errorf("quantity = %d, se esperaba %d", trade.Quantity, quantity)
	}
	if trade.PricePerToken != pricePerToken {
		t.Errorf("pricePerToken = %q, se esperaba %q", trade.PricePerToken, pricePerToken)
	}
	if trade.TotalAmount != totalAmount {
		t.Errorf("totalAmount = %q, se esperaba %q", trade.TotalAmount, totalAmount)
	}
}

func p2pE2EAssertCash(t *testing.T, portfolio p2pE2EPortfolio, available, reserved string) {
	t.Helper()

	if portfolio.AvailableCash != available {
		t.Errorf("availableCash = %q, se esperaba %q", portfolio.AvailableCash, available)
	}
	if portfolio.ReservedCash != reserved {
		t.Errorf("reservedCash = %q, se esperaba %q", portfolio.ReservedCash, reserved)
	}
}

func p2pE2EAssertPosition(
	t *testing.T,
	portfolio p2pE2EPortfolio,
	playerID, quantity, available, reserved int64,
) {
	t.Helper()

	position, found := p2pE2EPositionOf(t, portfolio, playerID)
	if !found {
		t.Fatalf("el patrimonio no tiene una posición del jugador %d", playerID)
	}
	if position.Quantity != quantity || position.AvailableQuantity != available || position.ReservedQuantity != reserved {
		t.Errorf("la posición del jugador %d es total=%d disponible=%d reservado=%d, se esperaba %d/%d/%d",
			playerID, position.Quantity, position.AvailableQuantity, position.ReservedQuantity,
			quantity, available, reserved)
	}
}
