//go:build integration

package repository_test

import (
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/dao"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
)

func TestAnalyticsRepositorySnapshotComponeLosAgregados(t *testing.T) {
	db := startPostgres(t)
	daos := dao.NewContainer(db)
	repo := repository.NewAnalyticsRepository(daos.Analytics)

	userID := seedMarketUser(t, db)
	seedMarketAccount(t, db, model.Account{UserID: userID, AvailableBalance: model.CreditsFromUnits(100)})

	seedMarketPlayer(t, db)
	inactiveID := seedMarketPlayer(t, db)
	if _, err := db.ExecContext(t.Context(), `UPDATE players SET active = FALSE WHERE id = $1`, inactiveID); err != nil {
		t.Fatalf("no se pudo desactivar el jugador: %v", err)
	}

	if err := daos.StrategyActivation.Insert(t.Context(), model.StrategyActivation{StrategyID: 1, ActivatedBy: userID}); err != nil {
		t.Fatalf("no se pudo sembrar la activación: %v", err)
	}

	if _, err := db.ExecContext(t.Context(),
		`INSERT INTO sync_runs (type, trigger, status, started_at, finished_at, triggered_by)
		 VALUES ('players', 'manual', 'succeeded', $1, $1, $2)`,
		time.Now(), userID,
	); err != nil {
		t.Fatalf("no se pudo sembrar la corrida de sincronización: %v", err)
	}

	snapshot, err := repo.Snapshot(t.Context())
	if err != nil {
		t.Fatalf("Snapshot devolvió %v", err)
	}

	if snapshot.Market.CreditsInCirculation != model.CreditsFromUnits(100) {
		t.Errorf("CreditsInCirculation = %d, se esperaba 100 créditos", snapshot.Market.CreditsInCirculation)
	}
	if snapshot.Players.ActivePlayers != 1 {
		t.Errorf("ActivePlayers = %d, se esperaba 1", snapshot.Players.ActivePlayers)
	}
	if !snapshot.Scoring.HasActiveStrategy || snapshot.Scoring.ActiveStrategyID != 1 {
		t.Errorf("Scoring = %+v, se esperaba la estrategia 1 activa", snapshot.Scoring)
	}
	if len(snapshot.Scoring.ScoreDistribution) != model.AnalyticsScoreDistributionBuckets {
		t.Errorf("ScoreDistribution tiene %d baldes, se esperaban %d", len(snapshot.Scoring.ScoreDistribution), model.AnalyticsScoreDistributionBuckets)
	}
	if len(snapshot.Players.LastSyncRuns) != 1 || snapshot.Players.LastSyncRuns[0].Type != model.SyncTypePlayers {
		t.Errorf("LastSyncRuns = %+v, se esperaba una corrida de 'players'", snapshot.Players.LastSyncRuns)
	}
}

func TestAnalyticsRepositorySnapshotPlataformaVaciaNoFalla(t *testing.T) {
	db := startPostgres(t)
	daos := dao.NewContainer(db)
	repo := repository.NewAnalyticsRepository(daos.Analytics)

	snapshot, err := repo.Snapshot(t.Context())
	if err != nil {
		t.Fatalf("Snapshot devolvió %v", err)
	}

	if snapshot.Scoring.HasActiveStrategy {
		t.Error("no debería haber una estrategia activa")
	}
	if snapshot.Players.ActivePlayers != 0 {
		t.Errorf("ActivePlayers = %d, se esperaba 0", snapshot.Players.ActivePlayers)
	}
	if len(snapshot.Players.LastSyncRuns) != 0 {
		t.Errorf("LastSyncRuns = %+v, se esperaba vacío", snapshot.Players.LastSyncRuns)
	}
}
