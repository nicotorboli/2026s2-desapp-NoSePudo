package controller_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/middleware"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
)

const p2pCtrlToken = "11111111-1111-4111-8111-111111111111"

type fakeP2PEndpointsService struct {
	err           error
	cancelActor   string
	getToken      string
	acceptToken   string
	acceptActor   string
	cancelToken   string
	player        model.Player
	session       model.P2PSession
	trade         model.Trade
	acceptBuyerID int64
	cancelActorID int64
	getCalled     bool
	acceptCalled  bool
	cancelCalled  bool
}

func (f *fakeP2PEndpointsService) Create(context.Context, service.CreateP2PCommand) (model.P2PSession, model.Player, error) {
	return f.session, f.player, f.err
}

func (f *fakeP2PEndpointsService) Get(_ context.Context, token string) (model.P2PSession, model.Player, error) {
	f.getCalled = true
	f.getToken = token

	return f.session, f.player, f.err
}

func (f *fakeP2PEndpointsService) Accept(_ context.Context, token string, buyerID int64, actor string) (model.Trade, error) {
	f.acceptCalled = true
	f.acceptToken = token
	f.acceptBuyerID = buyerID
	f.acceptActor = actor

	return f.trade, f.err
}

func (f *fakeP2PEndpointsService) Cancel(_ context.Context, token string, actorID int64, actor string) error {
	f.cancelCalled = true
	f.cancelToken = token
	f.cancelActorID = actorID
	f.cancelActor = actor

	return f.err
}

const p2pCtrlMalformedValue = "no-es-un-uuid"

func p2pCtrlCall(
	t *testing.T,
	endpoint httphandler.Endpoint,
	method string,
	token string,
	actor *middleware.Actor,
	body string,
) (int, map[string]any) {
	t.Helper()

	handler := httphandler.Wrap(endpoint, slog.New(slog.NewTextHandler(io.Discard, nil)))

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	request := httptest.NewRequestWithContext(t.Context(), method, "/p2p/sessions/"+token, reader)
	if token != "" {
		request.SetPathValue("token", token)
	}
	if actor != nil {
		request = request.WithContext(middleware.WithActor(request.Context(), *actor))
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	var decoded map[string]any
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("la respuesta no es JSON: %v (%s)", err, recorder.Body.String())
		}
	}

	return recorder.Code, decoded
}

func p2pCtrlSession() model.P2PSession {
	return model.P2PSession{
		ID:          9,
		Token:       p2pCtrlToken,
		SellerID:    11,
		SellerEmail: "vendedor@test.local",
		PlayerID:    7,
		Quantity:    5,
		Price:       model.CreditsFromUnits(2),
		Status:      model.P2PStatusPending,
		CreatedAt:   time.Date(2026, time.November, 16, 12, 0, 0, 0, time.UTC),
		ExpiresAt:   time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC),
	}
}

func TestP2PGetEndpointDevuelveLaSesionElJugadorYLaUrl(t *testing.T) {
	fake := &fakeP2PEndpointsService{
		session: p2pCtrlSession(),
		player:  model.Player{ID: 7, Name: "Jugador", ClubName: "Club"},
	}
	actor := anActor()

	status, body := p2pCtrlCall(t, controller.NewP2PController(fake).Get(), http.MethodGet, p2pCtrlToken, &actor, "")

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200: %v", status, body)
	}
	if !fake.getCalled {
		t.Fatal("el service no fue invocado")
	}
	if fake.getToken != p2pCtrlToken {
		t.Errorf("el service recibió el token %q", fake.getToken)
	}

	p2pCtrlAssertSessionBody(t, body)
}

func p2pCtrlAssertSessionBody(t *testing.T, body map[string]any) {
	t.Helper()

	if body["token"] != p2pCtrlToken {
		t.Errorf("token = %v", body["token"])
	}
	if body["sessionUrl"] != "/?token="+p2pCtrlToken {
		t.Errorf("sessionUrl = %v", body["sessionUrl"])
	}
	if body["status"] != string(model.P2PStatusPending) {
		t.Errorf("status = %v", body["status"])
	}
	if body["quantity"] != float64(5) {
		t.Errorf("quantity = %v", body["quantity"])
	}
	if body["pricePerToken"] != "2.0000" {
		t.Errorf("pricePerToken = %v", body["pricePerToken"])
	}
	if body["totalAmount"] != "10.0000" {
		t.Errorf("totalAmount = %v", body["totalAmount"])
	}

	seller, ok := body["seller"].(map[string]any)
	if !ok || seller["id"] != float64(11) || seller["email"] != "vendedor@test.local" {
		t.Errorf("seller = %v", body["seller"])
	}

	player, ok := body["player"].(map[string]any)
	if !ok || player["id"] != float64(7) || player["name"] != "Jugador" || player["clubName"] != "Club" {
		t.Errorf("player = %v", body["player"])
	}
}

func TestP2PGetEndpointRechazaUnTokenFaltanteOMalformadoAntesDelService(t *testing.T) {
	cases := []struct {
		token string
		name  string
	}{
		{name: "faltante", token: ""},
		{name: "malformado", token: p2pCtrlMalformedValue},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeP2PEndpointsService{session: p2pCtrlSession()}
			actor := anActor()

			status, _ := p2pCtrlCall(t, controller.NewP2PController(fake).Get(), http.MethodGet, c.token, &actor, "")

			if status != http.StatusBadRequest {
				t.Errorf("status = %d, se esperaba 400", status)
			}
			if fake.getCalled {
				t.Error("el service corrió con un token inválido")
			}
		})
	}
}

func TestP2PGetEndpointTraduceLosErroresDeBusquedaA404(t *testing.T) {
	cases := []struct {
		err  error
		name string
	}{
		{name: "sesión inexistente", err: model.ErrP2PSessionNotFound},
		{name: "jugador inexistente", err: service.ErrNotFound},
		{name: "jugador inactivo", err: service.ErrPlayerInactive},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeP2PEndpointsService{err: c.err}
			actor := anActor()

			status, _ := p2pCtrlCall(t, controller.NewP2PController(fake).Get(), http.MethodGet, p2pCtrlToken, &actor, "")

			if status != http.StatusNotFound {
				t.Errorf("status = %d, se esperaba 404", status)
			}
		})
	}
}

func TestP2PGetEndpointDevuelveUnaSesionExpiradaCon200(t *testing.T) {
	session := p2pCtrlSession()
	session.Status = model.P2PStatusExpired
	fake := &fakeP2PEndpointsService{
		session: session,
		player:  model.Player{ID: 7, Name: "Jugador", ClubName: "Club"},
	}
	actor := anActor()

	status, body := p2pCtrlCall(t, controller.NewP2PController(fake).Get(), http.MethodGet, p2pCtrlToken, &actor, "")

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200: %v", status, body)
	}
	if body["status"] != string(model.P2PStatusExpired) {
		t.Errorf("status = %v, se esperaba EXPIRED", body["status"])
	}
}

func TestP2PAcceptEndpointRechazaSinActorOConTokenInvalidoAntesDelService(t *testing.T) {
	t.Run("sin actor", func(t *testing.T) {
		fake := &fakeP2PEndpointsService{}

		status, _ := p2pCtrlCall(t, controller.NewP2PController(fake).Accept(), http.MethodPost, p2pCtrlToken, nil, "")

		if status != http.StatusUnauthorized {
			t.Errorf("status = %d, se esperaba 401", status)
		}
		if fake.acceptCalled {
			t.Error("el service corrió sin actor")
		}
	})

	t.Run("token inválido", func(t *testing.T) {
		fake := &fakeP2PEndpointsService{}
		actor := anActor()

		status, _ := p2pCtrlCall(t, controller.NewP2PController(fake).Accept(), http.MethodPost, p2pCtrlMalformedValue, &actor, "")

		if status != http.StatusBadRequest {
			t.Errorf("status = %d, se esperaba 400", status)
		}
		if fake.acceptCalled {
			t.Error("el service corrió con un token inválido")
		}
	})
}

func TestP2PAcceptEndpointDevuelveLaOperacion(t *testing.T) {
	executedAt := time.Date(2026, time.November, 16, 12, 1, 0, 0, time.UTC)
	fake := &fakeP2PEndpointsService{
		trade: model.Trade{
			ID:          31,
			BuyerID:     42,
			SellerID:    11,
			PlayerID:    7,
			Quantity:    5,
			Price:       model.CreditsFromUnits(2),
			TotalAmount: model.CreditsFromUnits(10),
			ExecutedAt:  executedAt,
		},
	}
	actor := anActor()

	status, body := p2pCtrlCall(t, controller.NewP2PController(fake).Accept(), http.MethodPost, p2pCtrlToken, &actor, "")

	if status != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200: %v", status, body)
	}
	if fake.acceptToken != p2pCtrlToken {
		t.Errorf("el service recibió el token %q", fake.acceptToken)
	}
	if fake.acceptBuyerID != actor.ID {
		t.Errorf("el service recibió el comprador %d, se esperaba %d", fake.acceptBuyerID, actor.ID)
	}
	if fake.acceptActor != "user/42" {
		t.Errorf("el service recibió el actor %q", fake.acceptActor)
	}
	if body["tradeId"] != float64(31) {
		t.Errorf("tradeId = %v", body["tradeId"])
	}
	if body["sessionToken"] != p2pCtrlToken {
		t.Errorf("sessionToken = %v", body["sessionToken"])
	}
	if body["buyerId"] != float64(42) || body["sellerId"] != float64(11) || body["playerId"] != float64(7) {
		t.Errorf("las partes de la operación son inesperadas: %v", body)
	}
	if body["quantity"] != float64(5) {
		t.Errorf("quantity = %v", body["quantity"])
	}
	if body["pricePerToken"] != "2.0000" || body["totalAmount"] != "10.0000" {
		t.Errorf("los importes son inesperados: %v", body)
	}
	if body["executedAt"] != executedAt.Format(time.RFC3339) {
		t.Errorf("executedAt = %v, se esperaba %v", body["executedAt"], executedAt.Format(time.RFC3339))
	}
}

func TestP2PAcceptEndpointTraduceLosRechazosDelService(t *testing.T) {
	cases := []struct {
		err  error
		name string
		want int
	}{
		{name: "ya tomada", err: model.ErrP2PSessionAlreadyTaken, want: http.StatusConflict},
		{name: "autocompra", err: model.ErrP2PSessionSelfTrade, want: http.StatusConflict},
		{name: "no activa", err: model.ErrP2PSessionNotLive, want: http.StatusConflict},
		{name: "vencida", err: model.ErrP2PSessionExpired, want: http.StatusGone},
		{name: "saldo insuficiente", err: model.ErrInsufficientFunds, want: http.StatusUnprocessableEntity},
		{name: "tokens insuficientes", err: model.ErrInsufficientTokens, want: http.StatusUnprocessableEntity},
		{name: "posición inexistente", err: model.ErrPositionNotFound, want: http.StatusUnprocessableEntity},
		{name: "sesión inexistente", err: model.ErrP2PSessionNotFound, want: http.StatusNotFound},
		{name: "jugador inactivo", err: service.ErrPlayerInactive, want: http.StatusNotFound},
		{name: "cantidad inválida", err: service.ErrInvalidQuantity, want: http.StatusBadRequest},
		{name: "precio inválido", err: service.ErrInvalidPrice, want: http.StatusBadRequest},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeP2PEndpointsService{err: c.err}
			actor := anActor()

			status, _ := p2pCtrlCall(t, controller.NewP2PController(fake).Accept(), http.MethodPost, p2pCtrlToken, &actor, "")

			if status != c.want {
				t.Errorf("status = %d, se esperaba %d", status, c.want)
			}
		})
	}
}

func TestP2PCancelEndpointDevuelve204SinCuerpo(t *testing.T) {
	fake := &fakeP2PEndpointsService{}
	actor := anActor()

	status, body := p2pCtrlCall(t, controller.NewP2PController(fake).Cancel(), http.MethodPost, p2pCtrlToken, &actor, "")

	if status != http.StatusNoContent {
		t.Fatalf("status = %d, se esperaba 204", status)
	}
	if len(body) != 0 {
		t.Errorf("un 204 no lleva cuerpo: %v", body)
	}
	if !fake.cancelCalled {
		t.Fatal("el service no fue invocado")
	}
	if fake.cancelToken != p2pCtrlToken {
		t.Errorf("el service recibió el token %q", fake.cancelToken)
	}
	if fake.cancelActorID != actor.ID {
		t.Errorf("el service recibió el actor %d, se esperaba %d", fake.cancelActorID, actor.ID)
	}
	if fake.cancelActor != "user/42" {
		t.Errorf("el service recibió la auditoría %q", fake.cancelActor)
	}
}

func TestP2PCancelEndpointRechazaUnTokenInvalidoAntesDelService(t *testing.T) {
	fake := &fakeP2PEndpointsService{}
	actor := anActor()

	status, _ := p2pCtrlCall(t, controller.NewP2PController(fake).Cancel(), http.MethodPost, p2pCtrlMalformedValue, &actor, "")

	if status != http.StatusBadRequest {
		t.Errorf("status = %d, se esperaba 400", status)
	}
	if fake.cancelCalled {
		t.Error("el service corrió con un token inválido")
	}
}

func TestP2PCancelEndpointTraduceLosRechazosDelService(t *testing.T) {
	cases := []struct {
		err  error
		name string
		want int
	}{
		{name: "no es el vendedor", err: service.ErrP2PForbidden, want: http.StatusForbidden},
		{name: "sesión inexistente", err: model.ErrP2PSessionNotFound, want: http.StatusNotFound},
		{name: "no activa", err: model.ErrP2PSessionNotLive, want: http.StatusConflict},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeP2PEndpointsService{err: c.err}
			actor := anActor()

			status, _ := p2pCtrlCall(t, controller.NewP2PController(fake).Cancel(), http.MethodPost, p2pCtrlToken, &actor, "")

			if status != c.want {
				t.Errorf("status = %d, se esperaba %d", status, c.want)
			}
		})
	}
}
