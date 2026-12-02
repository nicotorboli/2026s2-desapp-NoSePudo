package e2e_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type marketOrdersTrade struct {
	ExecutedAt  string `json:"executedAt"`
	Price       string `json:"price"`
	TotalAmount string `json:"totalAmount"`
	Quantity    int64  `json:"quantity"`
}

type marketOrdersOrder struct {
	CreatedAt         string              `json:"createdAt"`
	Side              string              `json:"side"`
	TimeInForce       string              `json:"timeInForce"`
	Status            string              `json:"status"`
	Price             string              `json:"price"`
	Trades            []marketOrdersTrade `json:"trades"`
	ID                int64               `json:"id"`
	PlayerID          int64               `json:"playerId"`
	UserID            int64               `json:"userId"`
	Quantity          int64               `json:"quantity"`
	ExecutedQuantity  int64               `json:"executedQuantity"`
	RemainingQuantity int64               `json:"remainingQuantity"`
}

type marketOrdersCancelResponse struct {
	ReleasedCredits *string `json:"releasedCredits"`
	ReleasedTokens  *int64  `json:"releasedTokens"`
	Status          string  `json:"status"`
	ID              int64   `json:"id"`
}

type marketOrdersPosition struct {
	PlayerID          int64 `json:"playerId"`
	Quantity          int64 `json:"quantity"`
	AvailableQuantity int64 `json:"availableQuantity"`
	ReservedQuantity  int64 `json:"reservedQuantity"`
}

type marketOrdersPortfolio struct {
	AvailableCash string                 `json:"availableCash"`
	ReservedCash  string                 `json:"reservedCash"`
	Positions     []marketOrdersPosition `json:"positions"`
	UserID        int64                  `json:"userId"`
}

type marketOrdersTransaction struct {
	ExecutedAt  string `json:"executedAt"`
	PlayerName  string `json:"playerName"`
	Side        string `json:"side"`
	Price       string `json:"price"`
	TotalAmount string `json:"totalAmount"`
	ID          int64  `json:"id"`
	PlayerID    int64  `json:"playerId"`
	Quantity    int64  `json:"quantity"`
}

type marketOrdersTransactionPage struct {
	Items      []marketOrdersTransaction `json:"items"`
	Total      int64                     `json:"total"`
	Page       int                       `json:"page"`
	Limit      int                       `json:"limit"`
	TotalPages int                       `json:"totalPages"`
}

func marketOrdersPrepare(t *testing.T, stack *stack, howManyPlayers int) []int64 {
	t.Helper()

	stack.ensureSuperuser(t, "admin@nosepudo.test", "superclave-larga")
	players := stack.seedPlayers(t, howManyPlayers)

	if err := stack.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("el arranque del mercado devolvió %v", err)
	}

	return players
}

func marketOrdersPlace(t *testing.T, stack *stack, token, path string, payload map[string]any) marketOrdersOrder {
	t.Helper()

	status, body := stack.post(t, path, "Bearer "+token, payload)
	if status != http.StatusCreated {
		t.Fatalf("%s devolvió %d: %s", path, status, body)
	}

	return decodeInto[marketOrdersOrder](t, body)
}

func marketOrdersList(t *testing.T, stack *stack, token, query string) []marketOrdersOrder {
	t.Helper()

	path := "/orders"
	if query != "" {
		path += "?" + query
	}

	status, body := stack.get(t, path, "Bearer "+token)
	if status != http.StatusOK {
		t.Fatalf("listar las órdenes con %q devolvió %d: %s", query, status, body)
	}

	list := decodeInto[struct {
		Items []marketOrdersOrder `json:"items"`
	}](t, body)

	return list.Items
}

func marketOrdersFindOrder(t *testing.T, orders []marketOrdersOrder, id int64) (marketOrdersOrder, bool) {
	t.Helper()

	for _, order := range orders {
		if order.ID == id {
			return order, true
		}
	}

	return marketOrdersOrder{}, false
}

func marketOrdersCancel(t *testing.T, stack *stack, token string, orderID int64) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodDelete,
		fmt.Sprintf("%s/orders/%d", stack.server.URL, orderID), nil)
	if err != nil {
		t.Fatalf("no se pudo armar la cancelación: %v", err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := stack.server.Client().Do(request)
	if err != nil {
		t.Fatalf("la cancelación falló: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("no se pudo leer la respuesta: %v", err)
	}

	return response.StatusCode, string(body)
}

func marketOrdersPostRaw(t *testing.T, stack *stack, path, token, payload string) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, stack.server.URL+path, strings.NewReader(payload))
	if err != nil {
		t.Fatalf("no se pudo armar la petición: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := stack.server.Client().Do(request)
	if err != nil {
		t.Fatalf("la petición falló: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("no se pudo leer la respuesta: %v", err)
	}

	return response.StatusCode, string(body)
}

func marketOrdersPortfolioOf(t *testing.T, stack *stack, token string, userID int64) marketOrdersPortfolio {
	t.Helper()

	status, body := stack.get(t, fmt.Sprintf("/users/%d/portfolio", userID), "Bearer "+token)
	if status != http.StatusOK {
		t.Fatalf("el patrimonio del usuario %d devolvió %d: %s", userID, status, body)
	}

	return decodeInto[marketOrdersPortfolio](t, body)
}

func marketOrdersPositionOf(t *testing.T, portfolio marketOrdersPortfolio, playerID int64) (marketOrdersPosition, bool) {
	t.Helper()

	for _, position := range portfolio.Positions {
		if position.PlayerID == playerID {
			return position, true
		}
	}

	return marketOrdersPosition{}, false
}

func marketOrdersAssertCash(t *testing.T, portfolio marketOrdersPortfolio, available, reserved string) {
	t.Helper()

	if portfolio.AvailableCash != available {
		t.Errorf("availableCash = %q, se esperaba %q", portfolio.AvailableCash, available)
	}
	if portfolio.ReservedCash != reserved {
		t.Errorf("reservedCash = %q, se esperaba %q", portfolio.ReservedCash, reserved)
	}
}

func marketOrdersAssertPosition(
	t *testing.T,
	portfolio marketOrdersPortfolio,
	playerID, quantity, available, reserved int64,
) {
	t.Helper()

	position, found := marketOrdersPositionOf(t, portfolio, playerID)
	if !found {
		t.Fatalf("el patrimonio no tiene una posición del jugador %d", playerID)
	}
	if position.Quantity != quantity || position.AvailableQuantity != available || position.ReservedQuantity != reserved {
		t.Errorf("la posición del jugador %d es total=%d disponible=%d reservado=%d, se esperaba %d/%d/%d",
			playerID, position.Quantity, position.AvailableQuantity, position.ReservedQuantity,
			quantity, available, reserved)
	}
}

func marketOrdersTransactions(
	t *testing.T,
	stack *stack,
	token string,
	userID int64,
	query string,
) (int, marketOrdersTransactionPage) {
	t.Helper()

	path := fmt.Sprintf("/users/%d/transactions", userID)
	if query != "" {
		path += "?" + query
	}

	status, body := stack.get(t, path, "Bearer "+token)
	if status != http.StatusOK {
		return status, marketOrdersTransactionPage{}
	}

	return status, decodeInto[marketOrdersTransactionPage](t, body)
}

func marketOrdersAssertTransactionPage(
	t *testing.T,
	page marketOrdersTransactionPage,
	total int64,
	number, limit, totalPages int,
) {
	t.Helper()

	if page.Total != total {
		t.Errorf("total = %d, se esperaba %d", page.Total, total)
	}
	if page.Page != number {
		t.Errorf("page = %d, se esperaba %d", page.Page, number)
	}
	if page.Limit != limit {
		t.Errorf("limit = %d, se esperaba %d", page.Limit, limit)
	}
	if page.TotalPages != totalPages {
		t.Errorf("totalPages = %d, se esperaba %d", page.TotalPages, totalPages)
	}
}

func marketOrdersAssertBuyTransaction(t *testing.T, entry marketOrdersTransaction) {
	t.Helper()

	if entry.PlayerName == "" {
		t.Error("la operación listada no trae el nombre del jugador")
	}
	if entry.Side != string(model.SideBuy) {
		t.Errorf("side = %q, se esperaba BUY", entry.Side)
	}
	if entry.Quantity <= 0 {
		t.Errorf("quantity = %d, se esperaba mayor a cero", entry.Quantity)
	}
}

// Escenario: comprar a mercado contra el creador de mercado se ejecuta en el
// acto y deja el saldo, los tokens y la liquidación en orden.
func TestMercadoLaCompraDeMercadoSeEjecutaContraElCreador(t *testing.T) {
	stack := newStack(t)
	playerID := marketOrdersPrepare(t, stack, 1)[0]

	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	compradorID := stack.userIDOf(t, "comprador@nosepudo.test")

	order := marketOrdersPlace(t, stack, comprador, "/orders/buy", map[string]any{
		"playerId": playerID,
		"quantity": 3,
	})

	if order.Status != string(model.StatusFilled) || order.ExecutedQuantity != 3 || order.RemainingQuantity != 0 {
		t.Errorf("la compra quedó en %q ejecutada=%d restante=%d, se esperaba FILLED 3/0",
			order.Status, order.ExecutedQuantity, order.RemainingQuantity)
	}
	if order.Price != "1.0000" {
		t.Errorf("price = %q, se esperaba 1.0000", order.Price)
	}
	if len(order.Trades) != 1 {
		t.Fatalf("la compra informa %d ejecuciones, se esperaba 1", len(order.Trades))
	}
	if trade := order.Trades[0]; trade.Quantity != 3 || trade.Price != "1.0000" || trade.TotalAmount != "3.0000" {
		t.Errorf("la ejecución es %d@%s por %s", trade.Quantity, trade.Price, trade.TotalAmount)
	}

	patrimonio := marketOrdersPortfolioOf(t, stack, comprador, compradorID)
	marketOrdersAssertCash(t, patrimonio, "997.0000", "0.0000")
	marketOrdersAssertPosition(t, patrimonio, playerID, 3, 3, 0)

	if tokens := stack.tokensOfPlayer(t, playerID); tokens != 100 {
		t.Errorf("el jugador %d terminó con %d tokens, se esperaban exactamente 100", playerID, tokens)
	}
	if unbalanced := stack.unbalancedSettlements(t); unbalanced != 0 {
		t.Errorf("hay %d liquidaciones que no suman cero", unbalanced)
	}
}

// Escenario: una compra límite por debajo del libro queda viva con los créditos
// reservados, se lista entre las propias y al cancelarla se liberan.
func TestMercadoLaCompraLimiteQuedaReservadaYSeCancela(t *testing.T) {
	stack := newStack(t)
	playerID := marketOrdersPrepare(t, stack, 1)[0]

	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	compradorID := stack.userIDOf(t, "comprador@nosepudo.test")

	order := marketOrdersPlace(t, stack, comprador, "/orders/buy", map[string]any{
		"playerId": playerID,
		"quantity": 4,
		"price":    "0.5000",
	})

	if order.Status != string(model.StatusPending) || order.ExecutedQuantity != 0 || order.RemainingQuantity != 4 {
		t.Errorf("la compra límite quedó en %q ejecutada=%d restante=%d, se esperaba PENDING 0/4",
			order.Status, order.ExecutedQuantity, order.RemainingQuantity)
	}

	patrimonio := marketOrdersPortfolioOf(t, stack, comprador, compradorID)
	marketOrdersAssertCash(t, patrimonio, "998.0000", "2.0000")

	propias := marketOrdersList(t, stack, comprador, "")
	listada, found := marketOrdersFindOrder(t, propias, order.ID)
	if !found {
		t.Fatalf("la orden %d no aparece entre las órdenes vivas del comprador", order.ID)
	}
	if listada.Status != string(model.StatusPending) || listada.Price != "0.5000" || listada.RemainingQuantity != 4 {
		t.Errorf("la orden listada es %q a %s con %d restantes", listada.Status, listada.Price, listada.RemainingQuantity)
	}

	porJugador := marketOrdersList(t, stack, comprador, fmt.Sprintf("playerId=%d", playerID))
	if _, found := marketOrdersFindOrder(t, porJugador, order.ID); !found {
		t.Errorf("el filtro playerId=%d no devolvió la orden %d", playerID, order.ID)
	}

	status, body := marketOrdersCancel(t, stack, comprador, order.ID)
	if status != http.StatusOK {
		t.Fatalf("la cancelación devolvió %d: %s", status, body)
	}
	cancelled := decodeInto[marketOrdersCancelResponse](t, body)
	if cancelled.Status != string(model.StatusCancelled) {
		t.Errorf("la orden cancelada quedó en %q", cancelled.Status)
	}
	if cancelled.ReleasedCredits == nil || *cancelled.ReleasedCredits != "2.0000" {
		t.Errorf("releasedCredits = %v, se esperaba 2.0000", cancelled.ReleasedCredits)
	}
	if cancelled.ReleasedTokens != nil {
		t.Errorf("releasedTokens = %v, una compra no libera tokens", *cancelled.ReleasedTokens)
	}

	marketOrdersAssertCash(t, marketOrdersPortfolioOf(t, stack, comprador, compradorID), "1000.0000", "0.0000")
	if vivas := marketOrdersList(t, stack, comprador, ""); len(vivas) != 0 {
		t.Errorf("quedaron %d órdenes vivas tras cancelar", len(vivas))
	}
}

// Escenario: el vendedor compra tokens, otra cuenta deja una compra en reposo
// y la venta a mercado se cruza con ella en una liquidación que suma cero.
func TestMercadoLaVentaDeMercadoSeCruzaConUnaCompraEnReposo(t *testing.T) {
	stack := newStack(t)
	playerID := marketOrdersPrepare(t, stack, 1)[0]

	vendedor := stack.accessTokenFor(t, "vendedor@nosepudo.test", "una-contraseña-larga")
	contraparte := stack.accessTokenFor(t, "contraparte@nosepudo.test", "una-contraseña-larga")
	vendedorID := stack.userIDOf(t, "vendedor@nosepudo.test")
	contraparteID := stack.userIDOf(t, "contraparte@nosepudo.test")

	compra := marketOrdersPlace(t, stack, vendedor, "/orders/buy", map[string]any{
		"playerId": playerID,
		"quantity": 5,
	})
	if compra.Status != string(model.StatusFilled) {
		t.Fatalf("la compra previa del vendedor quedó en %q", compra.Status)
	}

	reposo := marketOrdersPlace(t, stack, contraparte, "/orders/buy", map[string]any{
		"playerId": playerID,
		"quantity": 5,
		"price":    "0.5000",
	})
	if reposo.Status != string(model.StatusPending) {
		t.Fatalf("la compra en reposo quedó en %q, se esperaba PENDING", reposo.Status)
	}

	marketOrdersAssertCash(t, marketOrdersPortfolioOf(t, stack, contraparte, contraparteID), "997.5000", "2.5000")

	if err := stack.marketMaker.RecordQuote(t.Context(), playerID,
		model.Credits(model.CreditScale/2), "rendimiento", "1"); err != nil {
		t.Fatalf("no se pudo recotizar al jugador %d: %v", playerID, err)
	}

	venta := marketOrdersPlace(t, stack, vendedor, "/orders/sell", map[string]any{
		"playerId": playerID,
		"quantity": 5,
	})
	if venta.Status != string(model.StatusFilled) || venta.ExecutedQuantity != 5 {
		t.Errorf("la venta quedó en %q con %d ejecutados, se esperaba FILLED 5", venta.Status, venta.ExecutedQuantity)
	}
	if len(venta.Trades) != 1 || venta.Trades[0].Price != "0.5000" || venta.Trades[0].TotalAmount != "2.5000" {
		t.Errorf("las ejecuciones de la venta son %+v", venta.Trades)
	}

	marketOrdersAssertCash(t, marketOrdersPortfolioOf(t, stack, vendedor, vendedorID), "997.5000", "0.0000")
	patrimonioContraparte := marketOrdersPortfolioOf(t, stack, contraparte, contraparteID)
	marketOrdersAssertCash(t, patrimonioContraparte, "997.5000", "0.0000")
	marketOrdersAssertPosition(t, patrimonioContraparte, playerID, 5, 5, 0)

	if unbalanced := stack.unbalancedSettlements(t); unbalanced != 0 {
		t.Errorf("hay %d liquidaciones que no suman cero", unbalanced)
	}
	if tokens := stack.tokensOfPlayer(t, playerID); tokens != 100 {
		t.Errorf("el jugador %d terminó con %d tokens, se esperaban exactamente 100", playerID, tokens)
	}
}

// Escenario: vender sin tener tokens se rechaza y una venta límite por encima
// del libro reserva los tokens hasta que se cancela.
func TestMercadoLaVentaSinTokensSeRechazaYLaVentaLimiteQuedaReservada(t *testing.T) {
	stack := newStack(t)
	playerID := marketOrdersPrepare(t, stack, 1)[0]

	vendedor := stack.accessTokenFor(t, "vendedor@nosepudo.test", "una-contraseña-larga")
	vendedorID := stack.userIDOf(t, "vendedor@nosepudo.test")

	status, body := stack.post(t, "/orders/sell", "Bearer "+vendedor, map[string]any{
		"playerId": playerID,
		"quantity": 1,
	})
	if status != http.StatusUnprocessableEntity {
		t.Errorf("vender sin tokens devolvió %d, se esperaba 422: %s", status, body)
	}
	if trades := stack.countRows(t, `SELECT COUNT(*) FROM market_trades WHERE buyer_id = $1 OR seller_id = $1`, vendedorID); trades != 0 {
		t.Errorf("la venta rechazada registró %d operaciones", trades)
	}

	compra := marketOrdersPlace(t, stack, vendedor, "/orders/buy", map[string]any{
		"playerId": playerID,
		"quantity": 5,
	})
	if compra.Status != string(model.StatusFilled) {
		t.Fatalf("la compra previa quedó en %q", compra.Status)
	}

	venta := marketOrdersPlace(t, stack, vendedor, "/orders/sell", map[string]any{
		"playerId": playerID,
		"quantity": 5,
		"price":    "5.0000",
	})
	if venta.Status != string(model.StatusPending) || venta.RemainingQuantity != 5 {
		t.Errorf("la venta límite quedó en %q con %d restantes, se esperaba PENDING 5", venta.Status, venta.RemainingQuantity)
	}

	patrimonio := marketOrdersPortfolioOf(t, stack, vendedor, vendedorID)
	marketOrdersAssertCash(t, patrimonio, "995.0000", "0.0000")
	marketOrdersAssertPosition(t, patrimonio, playerID, 5, 0, 5)

	if _, found := marketOrdersFindOrder(t, marketOrdersList(t, stack, vendedor, ""), venta.ID); !found {
		t.Errorf("la venta límite %d no aparece entre las órdenes vivas", venta.ID)
	}

	status, body = marketOrdersCancel(t, stack, vendedor, venta.ID)
	if status != http.StatusOK {
		t.Fatalf("la cancelación de la venta devolvió %d: %s", status, body)
	}
	cancelled := decodeInto[marketOrdersCancelResponse](t, body)
	if cancelled.Status != string(model.StatusCancelled) {
		t.Errorf("la venta cancelada quedó en %q", cancelled.Status)
	}
	if cancelled.ReleasedTokens == nil || *cancelled.ReleasedTokens != 5 {
		t.Errorf("releasedTokens = %v, se esperaban 5", cancelled.ReleasedTokens)
	}
	if cancelled.ReleasedCredits != nil {
		t.Errorf("releasedCredits = %v, una venta no libera créditos", *cancelled.ReleasedCredits)
	}

	marketOrdersAssertPosition(t, marketOrdersPortfolioOf(t, stack, vendedor, vendedorID), playerID, 5, 5, 0)
}

// Escenario: cada usuario lista sólo sus órdenes vivas y el filtro por jugador
// acota esa lista sin exponer las ajenas.
func TestMercadoLasOrdenesVivasSonSoloLasPropiasYElFiltroAplica(t *testing.T) {
	stack := newStack(t)
	players := marketOrdersPrepare(t, stack, 2)

	primero := stack.accessTokenFor(t, "primero@nosepudo.test", "una-contraseña-larga")
	segundo := stack.accessTokenFor(t, "segundo@nosepudo.test", "una-contraseña-larga")
	primeroID := stack.userIDOf(t, "primero@nosepudo.test")

	propia := marketOrdersPlace(t, stack, primero, "/orders/buy", map[string]any{
		"playerId": players[0],
		"quantity": 2,
		"price":    "0.5000",
	})
	marketOrdersPlace(t, stack, segundo, "/orders/buy", map[string]any{
		"playerId": players[1],
		"quantity": 3,
		"price":    "0.5000",
	})

	vivas := marketOrdersList(t, stack, primero, "")
	if len(vivas) != 1 || vivas[0].ID != propia.ID {
		t.Fatalf("el primero informa %d órdenes vivas y esperaba sólo la %d", len(vivas), propia.ID)
	}
	if vivas[0].UserID != primeroID {
		t.Errorf("la orden listada pertenece al usuario %d, se esperaba %d", vivas[0].UserID, primeroID)
	}

	filtradas := marketOrdersList(t, stack, primero, fmt.Sprintf("playerId=%d", players[0]))
	if len(filtradas) != 1 || filtradas[0].ID != propia.ID {
		t.Errorf("el filtro por el jugador %d devolvió %d órdenes", players[0], len(filtradas))
	}

	ajenas := marketOrdersList(t, stack, primero, fmt.Sprintf("playerId=%d", players[1]))
	if len(ajenas) != 0 {
		t.Errorf("el filtro por un jugador ajeno devolvió %d órdenes", len(ajenas))
	}

	status, _ := stack.get(t, "/orders?playerId=no-es-un-entero", "Bearer "+primero)
	if status != http.StatusBadRequest {
		t.Errorf("un filtro inválido devolvió %d, se esperaba 400", status)
	}
}

// Escenario: cancelar una orden ajena se niega, cancelar dos veces entra en
// conflicto y una orden inexistente no se encuentra.
func TestMercadoCancelarOrdenesAjenasRepetidasEInexistentes(t *testing.T) {
	stack := newStack(t)
	playerID := marketOrdersPrepare(t, stack, 1)[0]

	dueño := stack.accessTokenFor(t, "dueno@nosepudo.test", "una-contraseña-larga")
	ajeno := stack.accessTokenFor(t, "ajeno@nosepudo.test", "una-contraseña-larga")

	order := marketOrdersPlace(t, stack, dueño, "/orders/buy", map[string]any{
		"playerId": playerID,
		"quantity": 2,
		"price":    "0.5000",
	})

	status, _ := marketOrdersCancel(t, stack, ajeno, order.ID)
	if status != http.StatusForbidden {
		t.Errorf("cancelar una orden ajena devolvió %d, se esperaba 403", status)
	}

	status, body := marketOrdersCancel(t, stack, dueño, order.ID)
	if status != http.StatusOK {
		t.Fatalf("la cancelación propia devolvió %d: %s", status, body)
	}

	status, _ = marketOrdersCancel(t, stack, dueño, order.ID)
	if status != http.StatusConflict {
		t.Errorf("cancelar dos veces devolvió %d, se esperaba 409", status)
	}

	status, _ = marketOrdersCancel(t, stack, dueño, 999999)
	if status != http.StatusNotFound {
		t.Errorf("cancelar una orden inexistente devolvió %d, se esperaba 404", status)
	}
}

// Escenario: el historial pagina, muestra el nombre del jugador y respeta la
// autorización de cada usuario y del superusuario.
func TestMercadoLasTransaccionesPaginaNYAutorizan(t *testing.T) {
	stack := newStack(t)
	playerID := marketOrdersPrepare(t, stack, 1)[0]

	dueño := stack.accessTokenFor(t, "dueno@nosepudo.test", "una-contraseña-larga")
	ajeno := stack.accessTokenFor(t, "ajeno@nosepudo.test", "una-contraseña-larga")
	dueñoID := stack.userIDOf(t, "dueno@nosepudo.test")

	for _, quantity := range []int64{2, 3} {
		if order := marketOrdersPlace(t, stack, dueño, "/orders/buy", map[string]any{
			"playerId": playerID,
			"quantity": quantity,
		}); order.Status != string(model.StatusFilled) {
			t.Fatalf("la compra de %d tokens quedó en %q", quantity, order.Status)
		}
	}

	status, firstPage := marketOrdersTransactions(t, stack, dueño, dueñoID, "page=1&limit=1")
	if status != http.StatusOK {
		t.Fatalf("el historial propio devolvió %d", status)
	}
	marketOrdersAssertTransactionPage(t, firstPage, 2, 1, 1, 2)
	if len(firstPage.Items) != 1 {
		t.Fatalf("la primera página trajo %d operaciones, se esperaba 1", len(firstPage.Items))
	}
	marketOrdersAssertBuyTransaction(t, firstPage.Items[0])

	status, secondPage := marketOrdersTransactions(t, stack, dueño, dueñoID, "page=2&limit=1")
	if status != http.StatusOK || len(secondPage.Items) != 1 {
		t.Fatalf("la segunda página devolvió %d con %d operaciones", status, len(secondPage.Items))
	}
	if firstPage.Items[0].ID == secondPage.Items[0].ID {
		t.Error("las dos páginas repitieron la misma operación")
	}

	status, completo := marketOrdersTransactions(t, stack, dueño, dueñoID, "limit=10")
	if status != http.StatusOK || len(completo.Items) != 2 || completo.Total != 2 {
		t.Errorf("el historial completo devolvió %d con %d operaciones de %d", status, len(completo.Items), completo.Total)
	}

	status, _ = marketOrdersTransactions(t, stack, ajeno, dueñoID, "")
	if status != http.StatusForbidden {
		t.Errorf("leer el historial ajeno devolvió %d, se esperaba 403", status)
	}

	admin := stack.loginToken(t, "admin@nosepudo.test", "superclave-larga")
	status, _ = marketOrdersTransactions(t, stack, admin, dueñoID, "")
	if status != http.StatusOK {
		t.Errorf("el superusuario no pudo leer el historial ajeno: %d", status)
	}

	status, _ = marketOrdersTransactions(t, stack, dueño, dueñoID, "page=0")
	if status != http.StatusBadRequest {
		t.Errorf("una página inválida devolvió %d, se esperaba 400", status)
	}
}

func TestMercadoLasRutasDelMercadoExigenCredencial(t *testing.T) {
	stack := newStack(t)

	status, _ := stack.post(t, "/orders/sell", "", map[string]any{"playerId": 1, "quantity": 1})
	if status != http.StatusUnauthorized {
		t.Errorf("POST /orders/sell sin credencial devolvió %d, se esperaba 401", status)
	}

	status, _ = stack.get(t, "/orders", "")
	if status != http.StatusUnauthorized {
		t.Errorf("GET /orders sin credencial devolvió %d, se esperaba 401", status)
	}

	status, _ = marketOrdersCancel(t, stack, "", 1)
	if status != http.StatusUnauthorized {
		t.Errorf("DELETE /orders/1 sin credencial devolvió %d, se esperaba 401", status)
	}
}

func TestMercadoLosCuerposInvalidosSeRechazanSinCrearOrdenes(t *testing.T) {
	stack := newStack(t)
	playerID := marketOrdersPrepare(t, stack, 1)[0]

	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	compradorID := stack.userIDOf(t, "comprador@nosepudo.test")

	casos := []map[string]any{
		{"playerId": playerID, "quantity": 0},
		{"playerId": playerID},
		{"playerId": playerID, "quantity": 1, "price": "no-es-un-precio"},
		{"playerId": playerID, "quantity": 1, "price": "0.0000"},
		{"playerId": playerID, "quantity": 1, "timeInForce": "XYZ"},
		{"playerId": 0, "quantity": 1},
		{"playerId": playerID, "quantity": 1, "campo": true},
	}

	for i, payload := range casos {
		t.Run(fmt.Sprintf("caso %d", i+1), func(t *testing.T) {
			status, body := stack.post(t, "/orders/buy", "Bearer "+comprador, payload)
			if status != http.StatusBadRequest {
				t.Errorf("un cuerpo inválido devolvió %d, se esperaba 400: %s", status, body)
			}
		})
	}

	cuerposCrudos := []string{
		`{"playerId":`,
		``,
		`{"playerId":1,"quantity":1}{}`,
	}
	for i, payload := range cuerposCrudos {
		t.Run(fmt.Sprintf("cuerpo %d", i+1), func(t *testing.T) {
			status, body := marketOrdersPostRaw(t, stack, "/orders/buy", comprador, payload)
			if status != http.StatusBadRequest {
				t.Errorf("un cuerpo mal formado devolvió %d, se esperaba 400: %s", status, body)
			}
		})
	}

	status, _ := stack.post(t, "/orders/sell", "Bearer "+comprador, map[string]any{
		"playerId": playerID,
		"quantity": 1,
		"price":    "1.2.3",
	})
	if status != http.StatusBadRequest {
		t.Errorf("una venta con precio inválido devolvió %d, se esperaba 400", status)
	}

	if creadas := stack.countRows(t, `SELECT COUNT(*) FROM market_orders WHERE user_id = $1`, compradorID); creadas != 0 {
		t.Errorf("las peticiones inválidas crearon %d órdenes", creadas)
	}
	if trades := stack.countRows(t, `SELECT COUNT(*) FROM market_trades WHERE buyer_id = $1 OR seller_id = $1`, compradorID); trades != 0 {
		t.Errorf("las peticiones inválidas registraron %d operaciones", trades)
	}
}
