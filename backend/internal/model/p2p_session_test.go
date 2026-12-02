package model_test

import (
	"errors"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

const p2pFixtureIdentifier = "un-token-p2p"

func p2pSessionAt(status model.P2PSessionStatus, expiresAt time.Time) model.P2PSession {
	return model.P2PSession{
		ID:        1,
		Token:     p2pFixtureIdentifier,
		SellerID:  10,
		BuyerID:   nil,
		PlayerID:  20,
		Quantity:  3,
		Price:     model.CreditsFromUnits(2),
		Status:    status,
		CreatedAt: expiresAt.Add(-5 * time.Minute),
		ExpiresAt: expiresAt,
	}
}

func TestP2PSessionTotalAmountMultiplicaElPrecioPorLaCantidad(t *testing.T) {
	session := p2pSessionAt(model.P2PStatusPending, time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC))
	session.Quantity = 3
	session.Price = model.CreditsFromUnits(2)

	if got := session.TotalAmount(); got != model.CreditsFromUnits(6) {
		t.Errorf("TotalAmount() = %d, se esperaban %d", got, model.CreditsFromUnits(6))
	}
}

func TestP2PSessionTotalAmountEsCeroSinCantidadOSinPrecio(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)

	cases := []struct {
		name  string
		price model.Credits
		qty   int64
	}{
		{name: "cantidad cero", price: model.CreditsFromUnits(2), qty: 0},
		{name: "precio cero", price: 0, qty: 3},
		{name: "ambos cero", price: 0, qty: 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			session := p2pSessionAt(model.P2PStatusPending, expiresAt)
			session.Price = c.price
			session.Quantity = c.qty

			if got := session.TotalAmount(); got != 0 {
				t.Errorf("TotalAmount() = %d, se esperaba 0", got)
			}
		})
	}
}

func TestP2PSessionIsLiveSoloParaPendientes(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)

	cases := []struct {
		status model.P2PSessionStatus
		name   string
		want   bool
	}{
		{name: "pendiente", status: model.P2PStatusPending, want: true},
		{name: "completada", status: model.P2PStatusCompleted, want: false},
		{name: "cancelada", status: model.P2PStatusCancelled, want: false},
		{name: "expirada", status: model.P2PStatusExpired, want: false},
		{name: "sin estado", status: "", want: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			session := p2pSessionAt(c.status, expiresAt)

			if got := session.IsLive(); got != c.want {
				t.Errorf("IsLive() = %v, se esperaba %v", got, c.want)
			}
		})
	}
}

func TestP2PSessionIsExpiredComparaElVencimientoSoloEnPendientes(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)

	cases := []struct {
		status model.P2PSessionStatus
		name   string
		offset time.Duration
		want   bool
	}{
		{name: "pendiente antes del vencimiento", status: model.P2PStatusPending, offset: -time.Nanosecond, want: false},
		{name: "pendiente justo en el vencimiento", status: model.P2PStatusPending, offset: 0, want: true},
		{name: "pendiente después del vencimiento", status: model.P2PStatusPending, offset: time.Nanosecond, want: true},
		{name: "completada antes del vencimiento", status: model.P2PStatusCompleted, offset: -time.Hour, want: false},
		{name: "completada después del vencimiento", status: model.P2PStatusCompleted, offset: time.Hour, want: false},
		{name: "cancelada después del vencimiento", status: model.P2PStatusCancelled, offset: time.Hour, want: false},
		{name: "expirada después del vencimiento", status: model.P2PStatusExpired, offset: time.Hour, want: false},
		{name: "sin estado después del vencimiento", status: "", offset: time.Hour, want: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			session := p2pSessionAt(c.status, expiresAt)

			if got := session.IsExpired(expiresAt.Add(c.offset)); got != c.want {
				t.Errorf("IsExpired() = %v, se esperaba %v", got, c.want)
			}
		})
	}
}

func TestP2PSessionAcceptCompletaUnaOfertaPendiente(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)
	now := expiresAt.Add(-time.Minute)
	session := p2pSessionAt(model.P2PStatusPending, expiresAt)

	if err := session.Accept(77, now); err != nil {
		t.Fatalf("Accept devolvió %v", err)
	}
	if session.Status != model.P2PStatusCompleted {
		t.Errorf("Status = %s, se esperaba COMPLETED", session.Status)
	}
	if session.BuyerID == nil || *session.BuyerID != 77 {
		t.Errorf("BuyerID = %v, se esperaba 77", session.BuyerID)
	}
	if session.CompletedAt == nil || !session.CompletedAt.Equal(now) {
		t.Errorf("CompletedAt = %v, se esperaba %v", session.CompletedAt, now)
	}
}

func TestP2PSessionAcceptRechazaOfertasNoAceptablesSinMutarlas(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)

	buyerAjeno := int64(77)
	completedAt := expiresAt.Add(-time.Minute)

	cases := []struct {
		now     time.Time
		wantErr error
		name    string
		session model.P2PSession
		buyerID int64
	}{
		{
			name:    "justo en el vencimiento",
			session: p2pSessionAt(model.P2PStatusPending, expiresAt),
			buyerID: buyerAjeno,
			now:     expiresAt,
			wantErr: model.ErrP2PSessionExpired,
		},
		{
			name:    "ya vencida",
			session: p2pSessionAt(model.P2PStatusPending, expiresAt),
			buyerID: buyerAjeno,
			now:     expiresAt.Add(time.Second),
			wantErr: model.ErrP2PSessionExpired,
		},
		{
			name:    "estado expirado",
			session: p2pSessionAt(model.P2PStatusExpired, expiresAt),
			buyerID: buyerAjeno,
			now:     expiresAt.Add(-time.Minute),
			wantErr: model.ErrP2PSessionExpired,
		},
		{
			name:    "completada por otro",
			session: p2pSessionAt(model.P2PStatusCompleted, expiresAt),
			buyerID: buyerAjeno,
			now:     expiresAt.Add(-time.Minute),
			wantErr: model.ErrP2PSessionAlreadyTaken,
		},
		{
			name:    "cancelada",
			session: p2pSessionAt(model.P2PStatusCancelled, expiresAt),
			buyerID: buyerAjeno,
			now:     expiresAt.Add(-time.Minute),
			wantErr: model.ErrP2PSessionNotLive,
		},
		{
			name:    "sin estado",
			session: p2pSessionAt("", expiresAt),
			buyerID: buyerAjeno,
			now:     expiresAt.Add(-time.Minute),
			wantErr: model.ErrP2PSessionNotLive,
		},
		{
			name: "autocompra",
			session: func() model.P2PSession {
				session := p2pSessionAt(model.P2PStatusPending, expiresAt)
				session.SellerID = buyerAjeno
				return session
			}(),
			buyerID: buyerAjeno,
			now:     expiresAt.Add(-time.Minute),
			wantErr: model.ErrP2PSessionSelfTrade,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.session.Status == model.P2PStatusCompleted {
				id := buyerAjeno
				c.session.BuyerID = &id
				c.session.CompletedAt = &completedAt
			}
			before := c.session

			if err := c.session.Accept(c.buyerID, c.now); !errors.Is(err, c.wantErr) {
				t.Fatalf("Accept devolvió %v, se esperaba %v", err, c.wantErr)
			}
			if c.session != before {
				t.Error("una aceptación rechazada dejó la sesión modificada")
			}
		})
	}
}

func TestP2PSessionCancelCancelaUnaOfertaPendiente(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)
	now := expiresAt.Add(-time.Minute)
	session := p2pSessionAt(model.P2PStatusPending, expiresAt)

	if err := session.Cancel(now); err != nil {
		t.Fatalf("Cancel devolvió %v", err)
	}
	if session.Status != model.P2PStatusCancelled {
		t.Errorf("Status = %s, se esperaba CANCELLED", session.Status)
	}
	if session.CompletedAt == nil || !session.CompletedAt.Equal(now) {
		t.Errorf("CompletedAt = %v, se esperaba %v", session.CompletedAt, now)
	}
}

func TestP2PSessionCancelRechazaEstadosTerminalesSinMutarlos(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)
	now := expiresAt.Add(-time.Minute)

	for _, status := range []model.P2PSessionStatus{
		model.P2PStatusCompleted,
		model.P2PStatusCancelled,
		model.P2PStatusExpired,
		"",
	} {
		t.Run(string(status), func(t *testing.T) {
			session := p2pSessionAt(status, expiresAt)
			before := session

			if err := session.Cancel(now); !errors.Is(err, model.ErrP2PSessionNotLive) {
				t.Fatalf("Cancel devolvió %v, se esperaba ErrP2PSessionNotLive", err)
			}
			if session != before {
				t.Error("una cancelación rechazada dejó la sesión modificada")
			}
		})
	}
}

func TestP2PSessionExpireExpiraUnaOfertaPendiente(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)
	now := expiresAt.Add(time.Second)
	session := p2pSessionAt(model.P2PStatusPending, expiresAt)

	if err := session.Expire(now); err != nil {
		t.Fatalf("Expire devolvió %v", err)
	}
	if session.Status != model.P2PStatusExpired {
		t.Errorf("Status = %s, se esperaba EXPIRED", session.Status)
	}
	if session.CompletedAt == nil || !session.CompletedAt.Equal(now) {
		t.Errorf("CompletedAt = %v, se esperaba %v", session.CompletedAt, now)
	}
}

func TestP2PSessionExpireRechazaEstadosTerminalesSinMutarlos(t *testing.T) {
	expiresAt := time.Date(2026, time.November, 16, 12, 5, 0, 0, time.UTC)
	now := expiresAt.Add(time.Second)

	for _, status := range []model.P2PSessionStatus{
		model.P2PStatusCompleted,
		model.P2PStatusCancelled,
		model.P2PStatusExpired,
		"",
	} {
		t.Run(string(status), func(t *testing.T) {
			session := p2pSessionAt(status, expiresAt)
			before := session

			if err := session.Expire(now); !errors.Is(err, model.ErrP2PSessionNotLive) {
				t.Fatalf("Expire devolvió %v, se esperaba ErrP2PSessionNotLive", err)
			}
			if session != before {
				t.Error("una expiración rechazada dejó la sesión modificada")
			}
		})
	}
}
