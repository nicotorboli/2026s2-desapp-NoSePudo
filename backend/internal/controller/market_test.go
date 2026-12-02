package controller_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/middleware"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
)

type marketFakeService struct {
	err          error
	gotFilter    *int64
	marketOrders []model.Order
	openOrders   []model.Order
	gotCancel    service.CancelOrderCommand
	gotCommand   service.PlaceOrderCommand
	placed       service.PlacedOrder
	cancelled    service.CancelledOrder
	gotUserID    int64
	gotPlayerID  int64
	placeCalls   int
	openCalls    int
	marketCalls  int
	cancelCalls  int
}

func (f *marketFakeService) PlaceOrder(
	_ context.Context,
	command service.PlaceOrderCommand,
) (service.PlacedOrder, error) {
	f.placeCalls++
	f.gotCommand = command

	return f.placed, f.err
}

func (f *marketFakeService) CancelOrder(
	_ context.Context,
	command service.CancelOrderCommand,
) (service.CancelledOrder, error) {
	f.cancelCalls++
	f.gotCancel = command

	return f.cancelled, f.err
}

func (f *marketFakeService) ListOpenOrders(
	_ context.Context,
	userID int64,
	playerID *int64,
) ([]model.Order, error) {
	f.openCalls++
	f.gotUserID = userID

	if playerID != nil {
		filter := *playerID
		f.gotFilter = &filter
	} else {
		f.gotFilter = nil
	}

	return f.openOrders, f.err
}

func (f *marketFakeService) ListMarketOrders(_ context.Context, playerID int64) ([]model.Order, error) {
	f.marketCalls++
	f.gotPlayerID = playerID

	return f.marketOrders, f.err
}

type marketFakePortfolioService struct {
	err           error
	gotRequester  model.User
	page          model.PageResult[service.TransactionEntry]
	portfolio     model.Portfolio
	gotPortfolio  int64
	gotTarget     int64
	gotPage       int
	gotLimit      int
	portfolioCall int
	txCall        int
}

func (f *marketFakePortfolioService) Portfolio(
	_ context.Context,
	requester model.User,
	targetUserID int64,
) (model.Portfolio, error) {
	f.portfolioCall++
	f.gotRequester = requester
	f.gotPortfolio = targetUserID

	return f.portfolio, f.err
}

func (f *marketFakePortfolioService) Transactions(
	_ context.Context,
	requester model.User,
	targetUserID int64,
	page, limit int,
) (model.PageResult[service.TransactionEntry], error) {
	f.txCall++
	f.gotRequester = requester
	f.gotTarget = targetUserID
	f.gotPage = page
	f.gotLimit = limit

	return f.page, f.err
}

// marketDo ejecuta un endpoint de mercado con la petición armada a mano. El
// actor nil simula una ruta registrada sin autenticación delante; pathValues
// publica los comodines de la ruta como lo haría el mux.
func marketDo(
	t *testing.T,
	endpoint httphandler.Endpoint,
	method, target, body string,
	actor *middleware.Actor,
	pathValues map[string]string,
) (int, []byte) {
	t.Helper()

	handler := httphandler.Wrap(endpoint, slog.New(slog.NewTextHandler(io.Discard, nil)))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		method,
		target,
		strings.NewReader(body),
	)
	if actor != nil {
		request = request.WithContext(middleware.WithActor(request.Context(), *actor))
	}
	for name, value := range pathValues {
		request.SetPathValue(name, value)
	}

	handler.ServeHTTP(recorder, request)

	return recorder.Code, recorder.Body.Bytes()
}

func marketDecode[T any](t *testing.T, raw []byte) T {
	t.Helper()

	var decoded T
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("la respuesta no es JSON: %v (%s)", err, string(raw))
	}

	return decoded
}

func marketAuthenticatedActor() *middleware.Actor {
	actor := anActor()

	return &actor
}

func marketNewController(
	market *marketFakeService,
	portfolio *marketFakePortfolioService,
) *controller.RestMarketController {
	return controller.NewMarketController(market, portfolio)
}

func TestMarketPlaceOrderRefusesWithoutAnActor(t *testing.T) {
	cases := map[string]func(*controller.RestMarketController) httphandler.Endpoint{
		"compra": (*controller.RestMarketController).PlaceBuyOrder,
		"venta":  (*controller.RestMarketController).PlaceSellOrder,
	}

	for name, endpoint := range cases {
		t.Run(name, func(t *testing.T) {
			market := &marketFakeService{}

			status, _ := marketDo(
				t,
				endpoint(marketNewController(market, &marketFakePortfolioService{})),
				http.MethodPost,
				"/orders/buy",
				`{"playerId":7,"quantity":5}`,
				nil,
				nil,
			)

			if status != http.StatusUnauthorized {
				t.Fatalf("status = %d, se esperaba 401", status)
			}
			if market.placeCalls != 0 {
				t.Error("el service operó sin que nadie hubiera sido autenticado")
			}
		})
	}
}

func TestMarketPlaceOrderRejectsAnInvalidBodyBeforeTheService(t *testing.T) {
	cases := map[string]string{
		"cuerpo vacío":            ``,
		"json malformado":         `{"playerId":7,`,
		"campo desconocido":       `{"playerId":7,"quantity":5,"otro":1}`,
		"cantidad cero":           `{"playerId":7,"quantity":0}`,
		"cantidad negativa":       `{"playerId":7,"quantity":-2}`,
		"jugador ausente":         `{"quantity":5}`,
		"jugador negativo":        `{"playerId":-7,"quantity":5}`,
		"precio no numérico":      `{"playerId":7,"quantity":5,"price":"abc"}`,
		"precio no positivo":      `{"playerId":7,"quantity":5,"price":"0"}`,
		"precio con cinco cifras": `{"playerId":7,"quantity":5,"price":"1.00001"}`,
		"vigencia desconocida":    `{"playerId":7,"quantity":5,"timeInForce":"XYZ"}`,
		"tipo de cantidad":        `{"playerId":7,"quantity":"cinco"}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			market := &marketFakeService{}
			actor := anActor()

			status, raw := marketDo(
				t,
				marketNewController(market, &marketFakePortfolioService{}).PlaceBuyOrder(),
				http.MethodPost,
				"/orders/buy",
				body,
				&actor,
				nil,
			)

			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, se esperaba 400 (%s)", status, string(raw))
			}
			if market.placeCalls != 0 {
				t.Error("el service no debía ser invocado con un cuerpo inválido")
			}
		})
	}
}

func TestMarketPlaceOrderConvertsTheDecimalPriceToScaledCredits(t *testing.T) {
	market := &marketFakeService{placed: service.PlacedOrder{Order: model.Order{ID: 1}}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).PlaceBuyOrder(),
		http.MethodPost,
		"/orders/buy",
		`{"playerId":7,"quantity":5,"price":"1.5","timeInForce":"GTC"}`,
		&actor,
		nil,
	)

	if status != http.StatusCreated {
		t.Fatalf("status = %d, se esperaba 201 (%s)", status, string(raw))
	}
	if market.gotCommand.Price == nil {
		t.Fatal("el service no recibió el precio")
	}
	if *market.gotCommand.Price != model.Credits(15000) {
		t.Errorf("el service recibió %d, se esperaba %d", *market.gotCommand.Price, model.Credits(15000))
	}
	if market.gotCommand.Side != model.SideBuy {
		t.Errorf("lado = %q, se esperaba %q", market.gotCommand.Side, model.SideBuy)
	}
	if market.gotCommand.UserID != 42 {
		t.Errorf("cuenta = %d, se esperaba 42", market.gotCommand.UserID)
	}
	if market.gotCommand.PlayerID != 7 {
		t.Errorf("jugador = %d, se esperaba 7", market.gotCommand.PlayerID)
	}
	if market.gotCommand.Quantity != 5 {
		t.Errorf("cantidad = %d, se esperaba 5", market.gotCommand.Quantity)
	}
	if market.gotCommand.Actor != "user/42" {
		t.Errorf("actor de auditoría = %q, se esperaba %q", market.gotCommand.Actor, "user/42")
	}
	if market.gotCommand.TimeInForce == nil || *market.gotCommand.TimeInForce != model.GoodTillCancelled {
		t.Errorf("vigencia = %v, se esperaba GTC", market.gotCommand.TimeInForce)
	}
}

func TestMarketPlaceOrderKeepsAMarketOrderWithoutPriceOrTimeInForce(t *testing.T) {
	market := &marketFakeService{}
	actor := anActor()

	if status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).PlaceBuyOrder(),
		http.MethodPost,
		"/orders/buy",
		`{"playerId":7,"quantity":5}`,
		&actor,
		nil,
	); status != http.StatusCreated {
		t.Fatalf("status = %d, se esperaba 201 (%s)", status, string(raw))
	}

	if market.gotCommand.Price != nil {
		t.Errorf("una orden de mercado no lleva precio, se recibió %d", *market.gotCommand.Price)
	}
	if market.gotCommand.TimeInForce != nil {
		t.Errorf("sin vigencia explícita se recibió %v", *market.gotCommand.TimeInForce)
	}
}

func TestMarketPlaceOrderSendsSideSellForTheSellEndpoint(t *testing.T) {
	market := &marketFakeService{}
	actor := anActor()

	if status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).PlaceSellOrder(),
		http.MethodPost,
		"/orders/sell",
		`{"playerId":7,"quantity":5}`,
		&actor,
		nil,
	); status != http.StatusCreated {
		t.Fatalf("status = %d, se esperaba 201 (%s)", status, string(raw))
	}

	if market.gotCommand.Side != model.SideSell {
		t.Errorf("lado = %q, se esperaba %q", market.gotCommand.Side, model.SideSell)
	}
}

func TestMarketPlaceOrderReturnsThePlacedOrder(t *testing.T) {
	executedAt := time.Date(2026, time.November, 20, 15, 0, 0, 0, time.UTC)
	market := &marketFakeService{placed: service.PlacedOrder{
		Order: model.Order{
			CreatedAt:        executedAt,
			Side:             model.SideBuy,
			TimeInForce:      model.FillOrKill,
			Status:           model.StatusFilled,
			ID:               11,
			UserID:           42,
			PlayerID:         7,
			Quantity:         5,
			ExecutedQuantity: 5,
			Price:            model.Credits(15000),
		},
		Trades: []model.Trade{{
			ID:          3,
			BuyerID:     42,
			SellerID:    8,
			PlayerID:    7,
			Quantity:    5,
			Price:       model.Credits(15000),
			TotalAmount: model.Credits(75000),
			ExecutedAt:  executedAt,
		}},
	}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).PlaceBuyOrder(),
		http.MethodPost,
		"/orders/buy",
		`{"playerId":7,"quantity":5}`,
		&actor,
		nil,
	)

	if status != http.StatusCreated {
		t.Fatalf("status = %d, se esperaba 201 (%s)", status, string(raw))
	}

	response := marketDecode[dto.OrderResponse](t, raw)
	if response.ID != 11 || response.Status != "FILLED" || response.Side != model.SideBuy {
		t.Errorf("order = %+v", response)
	}
	if response.Price != "1.5000" {
		t.Errorf("price = %q, se esperaba %q", response.Price, "1.5000")
	}
	if response.RemainingQuantity != 0 || response.ExecutedQuantity != 5 {
		t.Errorf("ejecutado/restante = %d/%d", response.ExecutedQuantity, response.RemainingQuantity)
	}
	if len(response.Trades) != 1 {
		t.Fatalf("trades = %d, se esperaba 1", len(response.Trades))
	}
	if response.Trades[0].TotalAmount != "7.5000" {
		t.Errorf("total de la ejecución = %q, se esperaba %q", response.Trades[0].TotalAmount, "7.5000")
	}
}

func TestMarketPlaceOrderTranslatesServiceErrors(t *testing.T) {
	cases := []struct {
		err    error
		name   string
		status int
	}{
		{name: "orden inexistente", err: service.ErrNotFound, status: http.StatusNotFound},
		{name: "jugador inactivo", err: service.ErrPlayerInactive, status: http.StatusNotFound},
		{name: "cuenta del mercado ausente", err: model.ErrAccountNotFound, status: http.StatusNotFound},
		{name: "prohibido", err: service.ErrForbidden, status: http.StatusForbidden},
		{name: "orden ajena", err: service.ErrNotOwner, status: http.StatusForbidden},
		{name: "sin liquidez", err: service.ErrNoLiquidity, status: http.StatusConflict},
		{name: "orden final", err: model.ErrOrderNotLive, status: http.StatusConflict},
		{name: "fondos insuficientes", err: model.ErrInsufficientFunds, status: http.StatusUnprocessableEntity},
		{name: "tokens insuficientes", err: model.ErrInsufficientTokens, status: http.StatusUnprocessableEntity},
		{name: "posición ausente", err: model.ErrPositionNotFound, status: http.StatusUnprocessableEntity},
		{name: "cantidad inválida", err: service.ErrInvalidQuantity, status: http.StatusBadRequest},
		{name: "precio inválido", err: service.ErrInvalidPrice, status: http.StatusBadRequest},
		{name: "lado desconocido", err: service.ErrUnknownSide, status: http.StatusBadRequest},
		{name: "envuelto en contexto", err: fmt.Errorf("operar: %w", service.ErrNoLiquidity), status: http.StatusConflict},
		{name: "error inesperado", err: errors.New("boom"), status: http.StatusInternalServerError},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			market := &marketFakeService{err: c.err}
			actor := anActor()

			status, raw := marketDo(
				t,
				marketNewController(market, &marketFakePortfolioService{}).PlaceBuyOrder(),
				http.MethodPost,
				"/orders/buy",
				`{"playerId":7,"quantity":5}`,
				&actor,
				nil,
			)

			if status != c.status {
				t.Fatalf("status = %d, se esperaba %d (%s)", status, c.status, string(raw))
			}

			body := marketDecode[map[string]string](t, raw)
			if body["error"] == "" {
				t.Errorf("la respuesta no trae mensaje: %s", string(raw))
			}
		})
	}
}

func marketAnOpenOrder() model.Order {
	return model.Order{
		CreatedAt:        time.Date(2026, time.November, 20, 15, 0, 0, 0, time.UTC),
		Side:             model.SideBuy,
		TimeInForce:      model.GoodTillCancelled,
		Status:           model.StatusPartiallyFilled,
		ID:               3,
		UserID:           42,
		PlayerID:         7,
		Quantity:         10,
		ExecutedQuantity: 4,
		Price:            model.Credits(15000),
	}
}

func TestMarketListOpenOrdersUsesTheActorAndNoFilterByDefault(t *testing.T) {
	market := &marketFakeService{openOrders: []model.Order{marketAnOpenOrder()}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).ListOpenOrders(),
		http.MethodGet,
		"/orders",
		"",
		&actor,
		nil,
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}
	if market.openCalls != 1 {
		t.Fatalf("ListOpenOrders se llamó %d veces", market.openCalls)
	}
	if market.gotUserID != 42 {
		t.Errorf("cuenta = %d, se esperaba 42", market.gotUserID)
	}
	if market.gotFilter != nil {
		t.Errorf("filtro = %d, se esperaba ninguno", *market.gotFilter)
	}

	response := marketDecode[dto.OrderListResponse](t, raw)
	if len(response.Items) != 1 {
		t.Fatalf("items = %d, se esperaba 1", len(response.Items))
	}
	item := response.Items[0]
	if item.ID != 3 || item.UserID != 42 || item.PlayerID != 7 {
		t.Errorf("order = %+v", item)
	}
	if item.Price != "1.5000" {
		t.Errorf("price = %q, se esperaba %q", item.Price, "1.5000")
	}
	if item.RemainingQuantity != 6 {
		t.Errorf("remainingQuantity = %d, se esperaba 6", item.RemainingQuantity)
	}
	if item.TimeInForce != "GTC" || item.Status != "PARTIALLY_FILLED" || item.Side != model.SideBuy {
		t.Errorf("order = %+v", item)
	}
}

func TestMarketListOpenOrdersPassesThePlayerFilter(t *testing.T) {
	market := &marketFakeService{}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).ListOpenOrders(),
		http.MethodGet,
		"/orders?playerId=7",
		"",
		&actor,
		nil,
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}
	if market.gotFilter == nil {
		t.Fatal("el filtro no llegó al service")
	}
	if *market.gotFilter != 7 {
		t.Errorf("filtro = %d, se esperaba 7", *market.gotFilter)
	}
	if market.openCalls != 1 || market.marketCalls != 0 {
		t.Errorf("llamadas: listado=%d mercado=%d", market.openCalls, market.marketCalls)
	}
}

func TestMarketListOpenOrdersRejectsAnInvalidPlayerFilter(t *testing.T) {
	for _, raw := range []string{"abc", "0", "-1", "1.5"} {
		t.Run(raw, func(t *testing.T) {
			market := &marketFakeService{}
			actor := anActor()

			status, body := marketDo(
				t,
				marketNewController(market, &marketFakePortfolioService{}).ListOpenOrders(),
				http.MethodGet,
				"/orders?playerId="+raw,
				"",
				&actor,
				nil,
			)

			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, se esperaba 400 (%s)", status, string(body))
			}
			if market.openCalls != 0 || market.marketCalls != 0 {
				t.Error("el service no debía ser invocado con un filtro inválido")
			}
		})
	}
}

func TestMarketListOpenOrdersPrefersTheMarketBookWhenBothFlagsArePresent(t *testing.T) {
	market := &marketFakeService{marketOrders: []model.Order{marketAnOpenOrder()}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).ListOpenOrders(),
		http.MethodGet,
		"/orders?market=true&playerId=7",
		"",
		&actor,
		nil,
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}
	if market.marketCalls != 1 {
		t.Fatalf("ListMarketOrders se llamó %d veces", market.marketCalls)
	}
	if market.openCalls != 0 {
		t.Errorf("se consultó el listado propio %d veces", market.openCalls)
	}
	if market.gotPlayerID != 7 {
		t.Errorf("jugador = %d, se esperaba 7", market.gotPlayerID)
	}
}

func TestMarketListOpenOrdersFallsBackWhenMarketHasNoPlayer(t *testing.T) {
	market := &marketFakeService{}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).ListOpenOrders(),
		http.MethodGet,
		"/orders?market=true",
		"",
		&actor,
		nil,
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}
	if market.openCalls != 1 || market.gotUserID != 42 || market.gotFilter != nil {
		t.Errorf("llamadas: listado=%d cuenta=%d filtro=%v", market.openCalls, market.gotUserID, market.gotFilter)
	}
	if market.marketCalls != 0 {
		t.Error("sin playerId no se consulta el libro del mercado")
	}
}

func TestMarketListOpenOrdersTranslatesServiceErrors(t *testing.T) {
	market := &marketFakeService{err: service.ErrNotFound}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).ListOpenOrders(),
		http.MethodGet,
		"/orders",
		"",
		&actor,
		nil,
	)

	if status != http.StatusNotFound {
		t.Fatalf("status = %d, se esperaba 404 (%s)", status, string(raw))
	}
}

func TestMarketCancelOrderRejectsAnInvalidIdentifier(t *testing.T) {
	for _, raw := range []string{"", "abc", "0", "-3"} {
		t.Run(raw, func(t *testing.T) {
			market := &marketFakeService{}

			status, body := marketDo(
				t,
				marketNewController(market, &marketFakePortfolioService{}).CancelOrder(),
				http.MethodDelete,
				"/orders/"+raw,
				"",
				marketAuthenticatedActor(),
				map[string]string{"id": raw},
			)

			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, se esperaba 400 (%s)", status, string(body))
			}
			if market.cancelCalls != 0 {
				t.Error("el service no debía ser invocado con un identificador inválido")
			}
		})
	}
}

func TestMarketCancelOrderReturnsTheReleasedCredits(t *testing.T) {
	market := &marketFakeService{cancelled: service.CancelledOrder{
		Order:           model.Order{ID: 3, Status: model.StatusCancelled},
		ReleasedCredits: model.Credits(15000),
	}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).CancelOrder(),
		http.MethodDelete,
		"/orders/3",
		"",
		&actor,
		map[string]string{"id": "3"},
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}
	if market.gotCancel.Actor != "user/42" {
		t.Errorf("actor de auditoría = %q", market.gotCancel.Actor)
	}
	if market.gotCancel.UserID != 42 {
		t.Errorf("cuenta = %d, se esperaba 42", market.gotCancel.UserID)
	}
	if market.gotCancel.OrderID != 3 {
		t.Errorf("orden = %d, se esperaba 3", market.gotCancel.OrderID)
	}

	response := marketDecode[dto.CancelOrderResponse](t, raw)
	if response.ID != 3 || response.Status != "CANCELLED" {
		t.Errorf("cancelación = %+v", response)
	}
	if response.ReleasedCredits == nil || *response.ReleasedCredits != "1.5000" {
		t.Errorf("releasedCredits = %v, se esperaba %q", response.ReleasedCredits, "1.5000")
	}
	if response.ReleasedTokens != nil {
		t.Errorf("releasedTokens = %v, se esperaba ninguno", *response.ReleasedTokens)
	}
}

func TestMarketCancelOrderReturnsTheReleasedTokens(t *testing.T) {
	market := &marketFakeService{cancelled: service.CancelledOrder{
		Order:          model.Order{ID: 4, Status: model.StatusCancelled},
		ReleasedTokens: 5,
	}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(market, &marketFakePortfolioService{}).CancelOrder(),
		http.MethodDelete,
		"/orders/4",
		"",
		&actor,
		map[string]string{"id": "4"},
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}

	response := marketDecode[dto.CancelOrderResponse](t, raw)
	if response.ReleasedTokens == nil || *response.ReleasedTokens != 5 {
		t.Errorf("releasedTokens = %v, se esperaba 5", response.ReleasedTokens)
	}
	if response.ReleasedCredits != nil {
		t.Errorf("releasedCredits = %v, se esperaba ninguno", *response.ReleasedCredits)
	}
}

func TestMarketCancelOrderTranslatesServiceErrors(t *testing.T) {
	cases := []struct {
		err    error
		name   string
		status int
	}{
		{name: "orden final", err: model.ErrOrderNotLive, status: http.StatusConflict},
		{name: "orden ajena", err: service.ErrNotOwner, status: http.StatusForbidden},
		{name: "orden inexistente", err: service.ErrNotFound, status: http.StatusNotFound},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			market := &marketFakeService{err: c.err}
			actor := anActor()

			status, raw := marketDo(
				t,
				marketNewController(market, &marketFakePortfolioService{}).CancelOrder(),
				http.MethodDelete,
				"/orders/3",
				"",
				&actor,
				map[string]string{"id": "3"},
			)

			if status != c.status {
				t.Fatalf("status = %d, se esperaba %d (%s)", status, c.status, string(raw))
			}
		})
	}
}

func marketAPortfolio() model.Portfolio {
	return model.Portfolio{
		UserID:           7,
		AvailableCash:    model.Credits(100000),
		ReservedCash:     model.Credits(50000),
		TokensValuation:  model.Credits(30000),
		TotalValue:       model.Credits(180000),
		UnrealizedResult: model.Credits(2000),
		Positions: []model.PortfolioPosition{{
			PlayerName:        "Jugador",
			ClubName:          "Club",
			PlayerPosition:    "Delantero",
			PlayerID:          7,
			Quantity:          3,
			AvailableQuantity: 2,
			ReservedQuantity:  1,
			AveragePrice:      model.Credits(40000),
			CurrentPrice:      model.Credits(50000),
			CurrentValuation:  model.Credits(150000),
			UnrealizedResult:  model.Credits(30000),
		}},
	}
}

func TestMarketPortfolioRejectsAnInvalidIdentifier(t *testing.T) {
	for _, raw := range []string{"", "abc", "0", "-2"} {
		t.Run(raw, func(t *testing.T) {
			portfolio := &marketFakePortfolioService{}

			status, body := marketDo(
				t,
				marketNewController(&marketFakeService{}, portfolio).Portfolio(),
				http.MethodGet,
				"/users/"+raw+"/portfolio",
				"",
				marketAuthenticatedActor(),
				map[string]string{"id": raw},
			)

			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, se esperaba 400 (%s)", status, string(body))
			}
			if portfolio.portfolioCall != 0 {
				t.Error("el service no debía ser invocado con un identificador inválido")
			}
		})
	}
}

func TestMarketPortfolioBuildsTheRequesterFromTheActor(t *testing.T) {
	portfolio := &marketFakePortfolioService{portfolio: marketAPortfolio()}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(&marketFakeService{}, portfolio).Portfolio(),
		http.MethodGet,
		"/users/7/portfolio",
		"",
		&actor,
		map[string]string{"id": "7"},
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}

	expected := model.User{ID: 42, Privilege: model.PrivilegeUser, Active: true}
	if portfolio.gotRequester != expected {
		t.Errorf("requester = %+v, se esperaba %+v", portfolio.gotRequester, expected)
	}
	if portfolio.gotPortfolio != 7 {
		t.Errorf("objetivo = %d, se esperaba 7", portfolio.gotPortfolio)
	}

	marketAssertPortfolioResponse(t, raw)
}

func marketAssertPortfolioResponse(t *testing.T, raw []byte) {
	t.Helper()

	response := marketDecode[dto.PortfolioResponse](t, raw)
	if response.UserID != 7 {
		t.Errorf("userId = %d, se esperaba 7", response.UserID)
	}
	if response.AvailableCash != "10.0000" || response.ReservedCash != "5.0000" {
		t.Errorf("saldos = %q/%q", response.AvailableCash, response.ReservedCash)
	}
	if response.TokensValuation != "3.0000" || response.TotalValue != "18.0000" {
		t.Errorf("valuación/total = %q/%q", response.TokensValuation, response.TotalValue)
	}
	if response.UnrealizedResult != "0.2000" {
		t.Errorf("resultado = %q, se esperaba %q", response.UnrealizedResult, "0.2000")
	}
	if len(response.Positions) != 1 {
		t.Fatalf("posiciones = %d, se esperaba 1", len(response.Positions))
	}
	position := response.Positions[0]
	if position.PlayerName != "Jugador" || position.PlayerID != 7 || position.Quantity != 3 {
		t.Errorf("posición = %+v", position)
	}
	if position.AveragePrice != "4.0000" || position.CurrentPrice != "5.0000" {
		t.Errorf("precios = %q/%q", position.AveragePrice, position.CurrentPrice)
	}
	if position.AvailableQuantity != 2 || position.ReservedQuantity != 1 {
		t.Errorf("disponible/reservado = %d/%d", position.AvailableQuantity, position.ReservedQuantity)
	}
}

func TestMarketPortfolioKeepsTheSuperuserPrivilege(t *testing.T) {
	portfolio := &marketFakePortfolioService{portfolio: marketAPortfolio()}
	actor := anActor()
	actor.Privilege = model.PrivilegeSuperuser

	if status, raw := marketDo(
		t,
		marketNewController(&marketFakeService{}, portfolio).Portfolio(),
		http.MethodGet,
		"/users/7/portfolio",
		"",
		&actor,
		map[string]string{"id": "7"},
	); status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}

	if portfolio.gotRequester.Privilege != model.PrivilegeSuperuser {
		t.Errorf("privilegio = %v, se esperaba superuser", portfolio.gotRequester.Privilege)
	}
	if !portfolio.gotRequester.Active {
		t.Error("el requester llegó inactivo")
	}
}

func TestMarketPortfolioTranslatesForbidden(t *testing.T) {
	portfolio := &marketFakePortfolioService{err: service.ErrForbidden}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(&marketFakeService{}, portfolio).Portfolio(),
		http.MethodGet,
		"/users/9/portfolio",
		"",
		&actor,
		map[string]string{"id": "9"},
	)

	if status != http.StatusForbidden {
		t.Fatalf("status = %d, se esperaba 403 (%s)", status, string(raw))
	}
}

func marketATransaction() service.TransactionEntry {
	return service.TransactionEntry{
		ExecutedAt:  time.Date(2026, time.November, 20, 15, 0, 0, 0, time.UTC),
		PlayerName:  "Jugador",
		Side:        model.SideSell,
		ID:          9,
		PlayerID:    7,
		Quantity:    2,
		Price:       model.Credits(15000),
		TotalAmount: model.Credits(30000),
	}
}

func TestMarketTransactionsUsesTheDefaultPageAndLimit(t *testing.T) {
	portfolio := &marketFakePortfolioService{page: model.PageResult[service.TransactionEntry]{
		Items:      []service.TransactionEntry{marketATransaction()},
		Total:      1,
		Page:       1,
		Limit:      20,
		TotalPages: 1,
	}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(&marketFakeService{}, portfolio).Transactions(),
		http.MethodGet,
		"/users/7/transactions",
		"",
		&actor,
		map[string]string{"id": "7"},
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}
	if portfolio.gotPage != 1 || portfolio.gotLimit != 20 {
		t.Errorf("página/límite = %d/%d, se esperaba 1/20", portfolio.gotPage, portfolio.gotLimit)
	}
	if portfolio.gotTarget != 7 {
		t.Errorf("objetivo = %d, se esperaba 7", portfolio.gotTarget)
	}
	if portfolio.gotRequester.ID != 42 || !portfolio.gotRequester.Active {
		t.Errorf("requester = %+v", portfolio.gotRequester)
	}

	marketAssertTransactionPage(t, raw)
}

func marketAssertTransactionPage(t *testing.T, raw []byte) {
	t.Helper()

	response := marketDecode[dto.TransactionPageResponse](t, raw)
	if response.Total != 1 || response.Page != 1 || response.Limit != 20 || response.TotalPages != 1 {
		t.Errorf("página = %+v", response)
	}
	if len(response.Items) != 1 {
		t.Fatalf("items = %d, se esperaba 1", len(response.Items))
	}
	entry := response.Items[0]
	if entry.ID != 9 || entry.Side != model.SideSell || entry.PlayerName != "Jugador" {
		t.Errorf("entrada = %+v", entry)
	}
	if entry.Price != "1.5000" || entry.TotalAmount != "3.0000" {
		t.Errorf("precio/total = %q/%q", entry.Price, entry.TotalAmount)
	}
}

func TestMarketTransactionsPassesAnExplicitPagination(t *testing.T) {
	portfolio := &marketFakePortfolioService{page: model.PageResult[service.TransactionEntry]{
		Page:       2,
		Limit:      5,
		TotalPages: 3,
	}}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(&marketFakeService{}, portfolio).Transactions(),
		http.MethodGet,
		"/users/7/transactions?page=2&limit=5",
		"",
		&actor,
		map[string]string{"id": "7"},
	)

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200 (%s)", status, string(raw))
	}
	if portfolio.gotPage != 2 || portfolio.gotLimit != 5 {
		t.Errorf("página/límite = %d/%d, se esperaba 2/5", portfolio.gotPage, portfolio.gotLimit)
	}

	response := marketDecode[dto.TransactionPageResponse](t, raw)
	if response.Page != 2 || response.Limit != 5 || response.TotalPages != 3 {
		t.Errorf("página = %+v", response)
	}
	if response.Items == nil {
		t.Error("la lista de items se serializó como null")
	}
}

func TestMarketTransactionsRejectsAnInvalidPagination(t *testing.T) {
	cases := map[string]string{
		"page no numérica":  "/users/7/transactions?page=abc",
		"page cero":         "/users/7/transactions?page=0",
		"page negativa":     "/users/7/transactions?page=-1",
		"limit no numérico": "/users/7/transactions?limit=x",
		"limit cero":        "/users/7/transactions?limit=0",
		"limit negativo":    "/users/7/transactions?limit=-5",
	}

	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			portfolio := &marketFakePortfolioService{}

			status, body := marketDo(
				t,
				marketNewController(&marketFakeService{}, portfolio).Transactions(),
				http.MethodGet,
				target,
				"",
				marketAuthenticatedActor(),
				map[string]string{"id": "7"},
			)

			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, se esperaba 400 (%s)", status, string(body))
			}
			if portfolio.txCall != 0 {
				t.Error("el service no debía ser invocado con paginación inválida")
			}
		})
	}
}

func TestMarketTransactionsRejectsAnInvalidIdentifier(t *testing.T) {
	portfolio := &marketFakePortfolioService{}

	status, body := marketDo(
		t,
		marketNewController(&marketFakeService{}, portfolio).Transactions(),
		http.MethodGet,
		"/users/abc/transactions",
		"",
		marketAuthenticatedActor(),
		map[string]string{"id": "abc"},
	)

	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, se esperaba 400 (%s)", status, string(body))
	}
	if portfolio.txCall != 0 {
		t.Error("el service no debía ser invocado con un identificador inválido")
	}
}

func TestMarketTransactionsTranslatesForbidden(t *testing.T) {
	portfolio := &marketFakePortfolioService{err: service.ErrForbidden}
	actor := anActor()

	status, raw := marketDo(
		t,
		marketNewController(&marketFakeService{}, portfolio).Transactions(),
		http.MethodGet,
		"/users/9/transactions",
		"",
		&actor,
		map[string]string{"id": "9"},
	)

	if status != http.StatusForbidden {
		t.Fatalf("status = %d, se esperaba 403 (%s)", status, string(raw))
	}
}

func TestMarketReadEndpointsRefuseWithoutAnActor(t *testing.T) {
	cases := map[string]struct {
		endpoint func(*controller.RestMarketController) httphandler.Endpoint
		path     map[string]string
		method   string
		target   string
	}{
		"listado": {
			endpoint: (*controller.RestMarketController).ListOpenOrders,
			method:   http.MethodGet,
			target:   "/orders",
		},
		"cancelación": {
			endpoint: (*controller.RestMarketController).CancelOrder,
			method:   http.MethodDelete,
			target:   "/orders/3",
			path:     map[string]string{"id": "3"},
		},
		"patrimonio": {
			endpoint: (*controller.RestMarketController).Portfolio,
			method:   http.MethodGet,
			target:   "/users/7/portfolio",
			path:     map[string]string{"id": "7"},
		},
		"transacciones": {
			endpoint: (*controller.RestMarketController).Transactions,
			method:   http.MethodGet,
			target:   "/users/7/transactions",
			path:     map[string]string{"id": "7"},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			market := &marketFakeService{}
			portfolio := &marketFakePortfolioService{}

			status, _ := marketDo(
				t,
				c.endpoint(marketNewController(market, portfolio)),
				c.method,
				c.target,
				"",
				nil,
				c.path,
			)

			if status != http.StatusUnauthorized {
				t.Fatalf("status = %d, se esperaba 401", status)
			}
			if market.openCalls != 0 || market.cancelCalls != 0 || portfolio.portfolioCall != 0 || portfolio.txCall != 0 {
				t.Error("el service corrió sin que nadie hubiera sido autenticado")
			}
		})
	}
}
