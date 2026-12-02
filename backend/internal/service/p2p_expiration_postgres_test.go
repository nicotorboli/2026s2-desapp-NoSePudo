//go:build integration

package service_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
)

func TestP2PExpirationJobStartExpiraUnaSesionVencidaDeInmediato(t *testing.T) {
	fixture := newP2PServiceFixture(t)
	playerID := fixture.seedPlayer(t)
	seller := fixture.seedUser(t, 0)
	fixture.seedPosition(t, seller, playerID, 5, 0)
	created := fixture.seedSession(t, seller, playerID, 3, model.CreditsFromUnits(2))

	if _, err := fixture.db.ExecContext(t.Context(),
		`UPDATE p2p_sessions SET expires_at = $1 WHERE id = $2`,
		fixture.clock.Add(-time.Minute), created.ID,
	); err != nil {
		t.Fatalf("no se pudo vencer la sesión: %v", err)
	}

	job := service.NewP2PExpirationJob(
		fixture.repo.P2PRepository,
		func() time.Time { return fixture.clock },
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	job.Start(ctx)
	defer job.Stop()

	stored, err := fixture.repo.GetByToken(ctx, created.Token)
	if err != nil {
		t.Fatalf("no se pudo releer la sesión: %v", err)
	}
	if stored.Status != model.P2PStatusExpired {
		t.Errorf("Status = %s, se esperaba EXPIRED", stored.Status)
	}
	if stored.CompletedAt == nil || !stored.CompletedAt.Equal(fixture.clock) {
		t.Errorf("CompletedAt = %v, se esperaba %v", stored.CompletedAt, fixture.clock)
	}

	position := fixture.position(t, seller, playerID)
	if position.AvailableQuantity != 5 || position.ReservedQuantity != 0 {
		t.Errorf("posición = %d disponibles/%d reservados, se esperaban 5/0",
			position.AvailableQuantity, position.ReservedQuantity)
	}
}
