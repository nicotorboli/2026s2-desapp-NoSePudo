//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/adapters/whoscored"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/dao"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
)

func newPlayerStatisticsService(t *testing.T, db *sql.DB) *service.PlayerStatisticsServiceImpl {
	t.Helper()
	daos := dao.NewContainer(db)
	repos := repository.NewContainer(db, daos)
	return service.NewPlayerStatisticsService(nil, repos.Player, repos.PlayerStatistics, nil, nil)
}

func TestPlayerStatisticsService_GetPlayerStatistics_NewestFirst(t *testing.T) {
	db := startStatisticsPostgres(t)
	svc := newPlayerStatisticsService(t, db)

	playerID := seedPlayer(t, db, "Bukayo Saka", "Arsenal FC", "PL")

	daos := dao.NewContainer(db)
	repo := repository.NewPlayerStatisticsRepository(db, daos.PlayerStatistics)

	if _, _, err := repo.SaveStatistics(t.Context(), []model.PlayerStatistics{
		{PlayerID: playerID, Goals: 10, Rating: 7.8},
	}); err != nil {
		t.Fatalf("primera SaveStatistics: %v", err)
	}
	if _, _, err := repo.SaveStatistics(t.Context(), []model.PlayerStatistics{
		{PlayerID: playerID, Goals: 11, Rating: 8.1},
	}); err != nil {
		t.Fatalf("segunda SaveStatistics: %v", err)
	}

	items, err := svc.GetPlayerStatistics(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetPlayerStatistics: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("esperaba 2 snapshots, obtuve %d", len(items))
	}
	if items[0].Goals != 11 || items[0].Rating != 8.1 {
		t.Errorf("la más reciente debe ir primero: %+v", items[0])
	}
	if items[1].Goals != 10 || items[1].Rating != 7.8 {
		t.Errorf("la más vieja debe ir después: %+v", items[1])
	}
}

func TestPlayerStatisticsService_GetPlayerStatistics_PlayerNotFound(t *testing.T) {
	db := startStatisticsPostgres(t)
	svc := newPlayerStatisticsService(t, db)

	if _, err := svc.GetPlayerStatistics(t.Context(), 999999); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("esperaba ErrNotFound, obtuve %v", err)
	}
}

func TestPlayerStatisticsService_GetPlayerStatistics_EmptyWhenNoRows(t *testing.T) {
	db := startStatisticsPostgres(t)
	svc := newPlayerStatisticsService(t, db)

	playerID := seedPlayer(t, db, "Lewis Dunk", "Brighton & Hove Albion FC", "PL")

	items, err := svc.GetPlayerStatistics(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetPlayerStatistics: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("esperaba lista vacía, obtuve %d", len(items))
	}
}

// blockingWhoscoredClient devuelve filas fijas por liga y se bloquea en la
// liga indicada hasta que el test libera proceed. Sirve para interceptar
// SyncStatistics exactamente entre el fin del ciclo de una liga y el
// comienzo del siguiente.
type blockingWhoscoredClient struct {
	rows        map[string][]whoscored.PlayerStatisticsRow
	proceed     chan struct{}
	reached     chan struct{}
	blockLeague string
	once        sync.Once
}

func (c *blockingWhoscoredClient) FetchLeagueStatistics(ctx context.Context, code string) ([]whoscored.PlayerStatisticsRow, error) {
	if code == c.blockLeague {
		c.once.Do(func() { close(c.reached) })
		<-c.proceed
	}
	return c.rows[code], nil
}

func TestPlayerStatisticsService_SyncStatistics_OuterBracketCoversAllLeagues(t *testing.T) {
	cache := service.NewRankingCache(time.Minute, 10)
	f := newScoreServiceFixtureWith(t, false, service.WithScoreRankingCache(cache))

	playerID := f.seedRatedPlayer(t, "Uno", 7.0) // liga "PL", club "Arsenal" por la fixture
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy: %v", err)
	}

	adapter := &blockingWhoscoredClient{
		rows: map[string][]whoscored.PlayerStatisticsRow{
			"PL": {{Name: "Uno", ClubName: "Arsenal", Rating: 9.0}},
		},
		blockLeague: "BL1", // defaultLeagues = PL, BL1, PD, SA, FL1: bloquea justo después de PL
		proceed:     make(chan struct{}),
		reached:     make(chan struct{}),
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	statsSvc := service.NewPlayerStatisticsService(
		adapter, f.repos.Player, f.repos.PlayerStatistics, f.svc, logger,
		service.WithPlayerStatisticsRankingCache(cache),
	)

	syncDone := make(chan error, 1)
	go func() {
		_, err := statsSvc.SyncStatistics(t.Context())
		syncDone <- err
	}()

	<-adapter.reached // PL ya completó fetch+save+RecalculateAfterSync; BL1 todavía no arrancó

	if _, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0); err != nil {
		t.Fatalf("ListRanking entre ligas (A): %v", err)
	}

	if _, err := f.db.ExecContext(t.Context(), `UPDATE players SET name = 'Despues' WHERE id = $1`, playerID); err != nil {
		t.Fatalf("no se pudo actualizar el nombre directamente: %v", err)
	}

	second, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking entre ligas (B): %v", err)
	}
	if second.Items[0].Name != "Despues" {
		t.Fatalf("con el bracket exterior activo, ningún ListRanking entre ligas debería quedar cacheado: got %q", second.Items[0].Name)
	}

	close(adapter.proceed)
	if err := <-syncDone; err != nil {
		t.Fatalf("SyncStatistics devolvió error: %v", err)
	}
}
