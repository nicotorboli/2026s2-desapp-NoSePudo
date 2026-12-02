//go:build integration

package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
)

type p2pServiceRecordingRepository struct {
	*repository.P2PRepository
	createActor   string
	cancelActor   string
	createCommand model.P2PSession
	createCalls   int
	cancelCalls   int
	cancelActorID int64
}

func (r *p2pServiceRecordingRepository) Create(
	ctx context.Context,
	session model.P2PSession,
	actor string,
) (model.P2PSession, error) {
	r.createCalls++
	r.createCommand = session
	r.createActor = actor

	return r.P2PRepository.Create(ctx, session, actor)
}

func (r *p2pServiceRecordingRepository) Cancel(
	ctx context.Context,
	token string,
	actorID int64,
	now time.Time,
	actor string,
) error {
	r.cancelCalls++
	r.cancelActorID = actorID
	r.cancelActor = actor

	return r.P2PRepository.Cancel(ctx, token, actorID, now, actor)
}

type p2pServiceFixture struct {
	*marketFixture
	service *service.P2PService
	repo    *p2pServiceRecordingRepository
}

func newP2PServiceFixture(t *testing.T) *p2pServiceFixture {
	t.Helper()

	base := newMarketFixture(t)
	repos := repository.NewContainer(base.db, base.daos)
	recorder := &p2pServiceRecordingRepository{P2PRepository: repos.P2P}

	return &p2pServiceFixture{
		marketFixture: base,
		service:       service.NewP2PService(recorder, repos.Player, func() time.Time { return base.clock }),
		repo:          recorder,
	}
}

func (f *p2pServiceFixture) seedSession(t *testing.T, sellerID, playerID, quantity int64, price model.Credits) model.P2PSession {
	t.Helper()

	created, _, err := f.service.Create(t.Context(), service.CreateP2PCommand{
		Actor:    fmt.Sprintf("user/%d", sellerID),
		SellerID: sellerID,
		PlayerID: playerID,
		Quantity: quantity,
		Price:    price,
	})
	if err != nil {
		t.Fatalf("no se pudo sembrar la sesión p2p: %v", err)
	}

	return created
}

func p2pServiceAuditActor(t *testing.T, fixture *p2pServiceFixture, entityID int64, action string) string {
	t.Helper()

	var actor string
	err := fixture.db.QueryRowContext(t.Context(),
		`SELECT actor FROM player_audit_logs
		 WHERE entity_type = 'p2p_session' AND entity_id = $1 AND action = $2
		 ORDER BY id DESC LIMIT 1`,
		entityID, action,
	).Scan(&actor)
	if err != nil {
		t.Fatalf("no se pudo leer la auditoría %s de la sesión %d: %v", action, entityID, err)
	}

	return actor
}

func TestP2PServiceCreateRechazaCantidadYPrecioInvalidosAntesDelRepositorio(t *testing.T) {
	fixture := newP2PServiceFixture(t)

	cases := []struct {
		wantErr error
		name    string
		command service.CreateP2PCommand
	}{
		{
			name:    "cantidad cero",
			command: service.CreateP2PCommand{SellerID: 1, PlayerID: 1, Quantity: 0, Price: model.CreditsFromUnits(1)},
			wantErr: service.ErrInvalidQuantity,
		},
		{
			name:    "cantidad negativa",
			command: service.CreateP2PCommand{SellerID: 1, PlayerID: 1, Quantity: -3, Price: model.CreditsFromUnits(1)},
			wantErr: service.ErrInvalidQuantity,
		},
		{
			name:    "precio cero",
			command: service.CreateP2PCommand{SellerID: 1, PlayerID: 1, Quantity: 1, Price: 0},
			wantErr: service.ErrInvalidPrice,
		},
		{
			name:    "precio negativo",
			command: service.CreateP2PCommand{SellerID: 1, PlayerID: 1, Quantity: 1, Price: -1},
			wantErr: service.ErrInvalidPrice,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := fixture.service.Create(t.Context(), c.command)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("Create devolvió %v, se esperaba %v", err, c.wantErr)
			}
			if fixture.repo.createCalls != 0 {
				t.Errorf("el repositorio recibió %d altas de una sesión inválida", fixture.repo.createCalls)
			}
		})
	}
}

func TestP2PServiceCreateTraduceJugadorDesconocidoEInactivo(t *testing.T) {
	fixture := newP2PServiceFixture(t)

	t.Run("jugador desconocido", func(t *testing.T) {
		_, _, err := fixture.service.Create(t.Context(), service.CreateP2PCommand{
			SellerID: 1,
			PlayerID: 999999,
			Quantity: 1,
			Price:    model.CreditsFromUnits(1),
		})
		if !errors.Is(err, service.ErrNotFound) {
			t.Fatalf("Create devolvió %v, se esperaba ErrNotFound", err)
		}
	})

	t.Run("jugador inactivo", func(t *testing.T) {
		playerID := fixture.seedPlayer(t)
		fixture.deactivatePlayer(t, playerID)

		_, _, err := fixture.service.Create(t.Context(), service.CreateP2PCommand{
			SellerID: 1,
			PlayerID: playerID,
			Quantity: 1,
			Price:    model.CreditsFromUnits(1),
		})
		if !errors.Is(err, service.ErrPlayerInactive) {
			t.Fatalf("Create devolvió %v, se esperaba ErrPlayerInactive", err)
		}
	})

	if fixture.repo.createCalls != 0 {
		t.Errorf("el repositorio recibió %d altas de un jugador inválido", fixture.repo.createCalls)
	}
}

func TestP2PServiceCreateArmaLaSesionPendienteConElRelojInyectado(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	fixture.seedPosition(t, seller, playerID, 5, 0)

	created, player, err := fixture.service.Create(t.Context(), service.CreateP2PCommand{
		Actor:    fmt.Sprintf("user/%d", seller),
		SellerID: seller,
		PlayerID: playerID,
		Quantity: 4,
		Price:    model.CreditsFromUnits(2),
	})
	if err != nil {
		t.Fatalf("Create devolvió %v", err)
	}

	if created.ID == 0 || created.Token == "" {
		t.Errorf("la sesión creada no tiene identificador ni token: %+v", created)
	}
	if created.SellerID != seller {
		t.Errorf("SellerID = %d, se esperaba %d", created.SellerID, seller)
	}
	if created.PlayerID != playerID {
		t.Errorf("PlayerID = %d, se esperaba %d", created.PlayerID, playerID)
	}
	if created.Quantity != 4 {
		t.Errorf("Quantity = %d, se esperaba 4", created.Quantity)
	}
	if created.Price != model.CreditsFromUnits(2) {
		t.Errorf("Price = %d, se esperaban %d", created.Price, model.CreditsFromUnits(2))
	}
	if created.Status != model.P2PStatusPending {
		t.Errorf("Status = %s, se esperaba PENDING", created.Status)
	}
	if !created.CreatedAt.Equal(fixture.clock) {
		t.Errorf("CreatedAt = %v, se esperaba %v", created.CreatedAt, fixture.clock)
	}
	if !created.ExpiresAt.Equal(fixture.clock.Add(5 * time.Minute)) {
		t.Errorf("ExpiresAt = %v, se esperaba %v", created.ExpiresAt, fixture.clock.Add(5*time.Minute))
	}
	if player.ID != playerID {
		t.Errorf("el jugador devuelto es %d, se esperaba %d", player.ID, playerID)
	}
	if fixture.repo.createCalls != 1 {
		t.Errorf("el repositorio recibió %d altas, se esperaba 1", fixture.repo.createCalls)
	}
	if fixture.repo.createActor != fmt.Sprintf("user/%d", seller) {
		t.Errorf("el repositorio recibió el actor %q", fixture.repo.createActor)
	}
}

func TestP2PServiceGetDevuelveLaSesionYElJugador(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	fixture.seedPosition(t, seller, playerID, 5, 0)
	created := fixture.seedSession(t, seller, playerID, 3, model.CreditsFromUnits(2))

	session, player, err := fixture.service.Get(t.Context(), created.Token)
	if err != nil {
		t.Fatalf("Get devolvió %v", err)
	}

	if session.ID != created.ID || session.Token != created.Token {
		t.Errorf("se devolvió la sesión %+v, se esperaba %+v", session, created)
	}
	if session.Status != model.P2PStatusPending {
		t.Errorf("Status = %s, se esperaba PENDING", session.Status)
	}
	if player.ID != playerID {
		t.Errorf("el jugador devuelto es %d, se esperaba %d", player.ID, playerID)
	}
}

func TestP2PServiceGetDevuelveErrP2PSessionNotFoundParaUnTokenDesconocido(t *testing.T) {
	fixture := newP2PServiceFixture(t)

	_, _, err := fixture.service.Get(t.Context(), "11111111-1111-4111-8111-111111111111")
	if !errors.Is(err, model.ErrP2PSessionNotFound) {
		t.Fatalf("Get devolvió %v, se esperaba ErrP2PSessionNotFound", err)
	}
}

func TestP2PServiceAcceptUsaElRelojYElActorInyectados(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	buyer := fixture.seedUser(t, model.CreditsFromUnits(10))
	fixture.seedPosition(t, seller, playerID, 4, 0)
	created := fixture.seedSession(t, seller, playerID, 4, model.CreditsFromUnits(2))
	actor := fmt.Sprintf("user/%d", buyer)

	trade, err := fixture.service.Accept(t.Context(), created.Token, buyer, actor)
	if err != nil {
		t.Fatalf("Accept devolvió %v", err)
	}

	if trade.ID == 0 {
		t.Errorf("la operación devuelta no tiene identificador: %+v", trade)
	}
	if trade.BuyerID != buyer || trade.SellerID != seller || trade.PlayerID != playerID {
		t.Errorf("las partes de la operación son inesperadas: %+v", trade)
	}
	if trade.Quantity != 4 || trade.Price != model.CreditsFromUnits(2) {
		t.Errorf("cantidad o precio inesperados: %+v", trade)
	}
	if trade.TotalAmount != model.CreditsFromUnits(8) {
		t.Errorf("TotalAmount = %d, se esperaban %d", trade.TotalAmount, model.CreditsFromUnits(8))
	}
	if trade.ExecutedAt.IsZero() {
		t.Error("ExecutedAt quedó sin asignar")
	}
	if trade.P2PSessionID == nil || *trade.P2PSessionID != created.ID {
		t.Errorf("P2PSessionID = %v, se esperaba %d", trade.P2PSessionID, created.ID)
	}
	if auditActor := p2pServiceAuditActor(t, fixture, created.ID, "ACCEPT"); auditActor != actor {
		t.Errorf("la auditoría registró el actor %q, se esperaba %q", auditActor, actor)
	}
}

func TestP2PServiceAcceptPropagaLosRechazosDelRepositorio(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	buyer1 := fixture.seedUser(t, model.CreditsFromUnits(10))
	buyer2 := fixture.seedUser(t, model.CreditsFromUnits(10))
	fixture.seedPosition(t, seller, playerID, 10, 0)

	t.Run("autocompra", func(t *testing.T) {
		created := fixture.seedSession(t, seller, playerID, 1, model.CreditsFromUnits(2))

		_, err := fixture.service.Accept(t.Context(), created.Token, seller, fmt.Sprintf("user/%d", seller))
		if !errors.Is(err, model.ErrP2PSessionSelfTrade) {
			t.Fatalf("Accept devolvió %v, se esperaba ErrP2PSessionSelfTrade", err)
		}
	})

	t.Run("ya tomada por otro", func(t *testing.T) {
		created := fixture.seedSession(t, seller, playerID, 1, model.CreditsFromUnits(2))

		if _, err := fixture.service.Accept(t.Context(), created.Token, buyer1, fmt.Sprintf("user/%d", buyer1)); err != nil {
			t.Fatalf("la primera aceptación devolvió %v", err)
		}

		_, err := fixture.service.Accept(t.Context(), created.Token, buyer2, fmt.Sprintf("user/%d", buyer2))
		if !errors.Is(err, model.ErrP2PSessionAlreadyTaken) {
			t.Fatalf("Accept devolvió %v, se esperaba ErrP2PSessionAlreadyTaken", err)
		}
	})

	t.Run("vencida", func(t *testing.T) {
		created := fixture.seedSession(t, seller, playerID, 1, model.CreditsFromUnits(2))

		fixture.clock = fixture.clock.Add(6 * time.Minute)

		_, err := fixture.service.Accept(t.Context(), created.Token, buyer1, fmt.Sprintf("user/%d", buyer1))
		if !errors.Is(err, model.ErrP2PSessionExpired) {
			t.Fatalf("Accept devolvió %v, se esperaba ErrP2PSessionExpired", err)
		}
	})
}

func TestP2PServiceCancelRechazaAUnUsuarioQueNoEsElVendedorAntesDelRepositorio(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	fixture.seedPosition(t, seller, playerID, 5, 0)
	created := fixture.seedSession(t, seller, playerID, 2, model.CreditsFromUnits(2))

	err := fixture.service.Cancel(t.Context(), created.Token, seller+1, fmt.Sprintf("user/%d", seller+1))
	if !errors.Is(err, service.ErrP2PForbidden) {
		t.Fatalf("Cancel devolvió %v, se esperaba ErrP2PForbidden", err)
	}
	if fixture.repo.cancelCalls != 0 {
		t.Errorf("el repositorio recibió %d cancelaciones de un usuario ajeno", fixture.repo.cancelCalls)
	}
}

func TestP2PServiceCancelCancelaLaOfertaDelVendedorYLiberaLosTokens(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	fixture.seedPosition(t, seller, playerID, 5, 0)
	created := fixture.seedSession(t, seller, playerID, 2, model.CreditsFromUnits(2))
	actor := fmt.Sprintf("user/%d", seller)

	if err := fixture.service.Cancel(t.Context(), created.Token, seller, actor); err != nil {
		t.Fatalf("Cancel devolvió %v", err)
	}

	session, err := fixture.repo.GetByToken(t.Context(), created.Token)
	if err != nil {
		t.Fatalf("no se pudo releer la sesión: %v", err)
	}
	if session.Status != model.P2PStatusCancelled {
		t.Errorf("Status = %s, se esperaba CANCELLED", session.Status)
	}
	if session.CompletedAt == nil || !session.CompletedAt.Equal(fixture.clock) {
		t.Errorf("CompletedAt = %v, se esperaba %v", session.CompletedAt, fixture.clock)
	}

	position := fixture.position(t, seller, playerID)
	if position.AvailableQuantity != 5 || position.ReservedQuantity != 0 {
		t.Errorf("la posición quedó disponible=%d reservada=%d, se esperaba disponible=5 reservada=0",
			position.AvailableQuantity, position.ReservedQuantity)
	}

	if auditActor := p2pServiceAuditActor(t, fixture, created.ID, "CANCEL"); auditActor != actor {
		t.Errorf("la auditoría registró el actor %q, se esperaba %q", auditActor, actor)
	}
	if fixture.repo.cancelCalls != 1 || fixture.repo.cancelActorID != seller || fixture.repo.cancelActor != actor {
		t.Errorf("el repositorio recibió la cancelación de %d con actor %q", fixture.repo.cancelActorID, fixture.repo.cancelActor)
	}
}

func TestP2PServiceCancelPropagaUnaSesionTerminalOInexistente(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	fixture.seedPosition(t, seller, playerID, 5, 0)
	created := fixture.seedSession(t, seller, playerID, 2, model.CreditsFromUnits(2))
	actor := fmt.Sprintf("user/%d", seller)

	if err := fixture.service.Cancel(t.Context(), created.Token, seller, actor); err != nil {
		t.Fatalf("la primera cancelación devolvió %v", err)
	}

	if err := fixture.service.Cancel(t.Context(), created.Token, seller, actor); !errors.Is(err, model.ErrP2PSessionNotLive) {
		t.Fatalf("Cancel devolvió %v, se esperaba ErrP2PSessionNotLive", err)
	}
	if err := fixture.service.Cancel(t.Context(), "11111111-1111-4111-8111-111111111111", seller, actor); !errors.Is(err, model.ErrP2PSessionNotFound) {
		t.Fatalf("Cancel devolvió %v, se esperaba ErrP2PSessionNotFound", err)
	}
}
