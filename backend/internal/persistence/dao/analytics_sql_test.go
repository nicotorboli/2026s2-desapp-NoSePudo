//go:build integration

package dao_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/dao"
)

func seedPlayerScoreAtPercentile(t *testing.T, db *sql.DB, playerID int64, percentile float64) {
	t.Helper()

	var statsID int64
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO player_statistics (player_id) VALUES ($1) RETURNING id`, playerID,
	).Scan(&statsID); err != nil {
		t.Fatalf("no se pudo sembrar las estadísticas: %v", err)
	}

	var histogramID int64
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO scoring_histograms (position, league_code, buckets) VALUES ('Midfielder', 'PL', ARRAY[]::bigint[]) RETURNING id`,
	).Scan(&histogramID); err != nil {
		t.Fatalf("no se pudo sembrar el histograma: %v", err)
	}

	if _, err := db.ExecContext(t.Context(),
		`INSERT INTO player_scores (player_id, statistics_id, strategy_id, weights, raw_score, percentile, histogram_id)
		 VALUES ($1, $2, 1, '{}'::jsonb, 0, $3, $4)`,
		playerID, statsID, percentile, histogramID,
	); err != nil {
		t.Fatalf("no se pudo sembrar el score: %v", err)
	}
}

func seedSyncRun(t *testing.T, db *sql.DB, typ model.SyncType, startedAt time.Time, actorID int64) {
	t.Helper()

	if _, err := db.ExecContext(t.Context(),
		`INSERT INTO sync_runs (type, trigger, status, started_at, finished_at, triggered_by)
		 VALUES ($1, 'manual', 'succeeded', $2, $2, $3)`,
		string(typ), startedAt, actorID,
	); err != nil {
		t.Fatalf("no se pudo sembrar la corrida de sincronización: %v", err)
	}
}

func TestAnalyticsSqlTradeVolumeSumaTotalY24Horas(t *testing.T) {
	db := startPostgres(t)
	orderDao := dao.NewOrderDao(db)
	tradeDao := dao.NewTradeDao(db)
	analyticsDao := dao.NewAnalyticsDao(db)

	mercado := sembrarMercado(t, orderDao, seedUser(t, db), seedUser(t, db), seedPlayer(t, db))

	reciente, err := tradeDao.Insert(t.Context(), nil, mercado.operacion(2, model.CreditsFromUnits(1)))
	if err != nil {
		t.Fatalf("Insert devolvió %v", err)
	}

	viejo, err := tradeDao.Insert(t.Context(), nil, mercado.operacion(3, model.CreditsFromUnits(1)))
	if err != nil {
		t.Fatalf("Insert devolvió %v", err)
	}
	_, err = db.ExecContext(t.Context(),
		`UPDATE market_trades SET executed_at = $1 WHERE id = $2`,
		time.Now().Add(-48*time.Hour), viejo.ID,
	)
	if err != nil {
		t.Fatalf("no se pudo retrasar la operación: %v", err)
	}

	analytics, err := analyticsDao.TradeVolume(t.Context())
	if err != nil {
		t.Fatalf("TradeVolume devolvió %v", err)
	}

	wantTotal := reciente.TotalAmount + viejo.TotalAmount
	if analytics.TotalVolume != wantTotal {
		t.Errorf("TotalVolume = %d, se esperaba %d", analytics.TotalVolume, wantTotal)
	}
	if analytics.Volume24h != reciente.TotalAmount {
		t.Errorf("Volume24h = %d, se esperaba %d", analytics.Volume24h, reciente.TotalAmount)
	}
	if analytics.TotalTrades != 2 {
		t.Errorf("TotalTrades = %d, se esperaba 2", analytics.TotalTrades)
	}
	if analytics.Trades24h != 1 {
		t.Errorf("Trades24h = %d, se esperaba 1", analytics.Trades24h)
	}
}

func TestAnalyticsSqlTradeVolumeSinOperacionesDevuelveCeros(t *testing.T) {
	db := startPostgres(t)
	analyticsDao := dao.NewAnalyticsDao(db)

	analytics, err := analyticsDao.TradeVolume(t.Context())
	if err != nil {
		t.Fatalf("TradeVolume devolvió %v", err)
	}
	if analytics.TotalVolume != 0 || analytics.Volume24h != 0 || analytics.TotalTrades != 0 || analytics.Trades24h != 0 {
		t.Errorf("analytics = %+v, se esperaban todos ceros", analytics)
	}
}

func TestAnalyticsSqlOrdersByStatusYLado(t *testing.T) {
	db := startPostgres(t)
	orderDao := dao.NewOrderDao(db)
	analyticsDao := dao.NewAnalyticsDao(db)

	buyerID := seedUser(t, db)
	sellerID := seedUser(t, db)
	playerID := seedPlayer(t, db)

	insertarOrden(t, orderDao, nil, nuevaOrden(buyerID, playerID, model.SideBuy, model.CreditsFromUnits(1), 10))
	insertarOrden(t, orderDao, nil, nuevaOrden(sellerID, playerID, model.SideSell, model.CreditsFromUnits(1), 10))
	cancelada := insertarOrden(t, orderDao, nil, nuevaOrden(buyerID, playerID, model.SideBuy, model.CreditsFromUnits(1), 5))
	if _, err := db.ExecContext(t.Context(), `UPDATE market_orders SET status = 'CANCELLED' WHERE id = $1`, cancelada.ID); err != nil {
		t.Fatalf("no se pudo cancelar la orden: %v", err)
	}

	byStatus, err := analyticsDao.OrdersByStatus(t.Context())
	if err != nil {
		t.Fatalf("OrdersByStatus devolvió %v", err)
	}
	if byStatus[model.StatusPending] != 2 || byStatus[model.StatusCancelled] != 1 {
		t.Errorf("byStatus = %+v", byStatus)
	}

	bySide, err := analyticsDao.OrdersBySide(t.Context())
	if err != nil {
		t.Fatalf("OrdersBySide devolvió %v", err)
	}
	if bySide[model.SideBuy] != 2 || bySide[model.SideSell] != 1 {
		t.Errorf("bySide = %+v", bySide)
	}
}

func TestAnalyticsSqlOrdersByStatusYLadoSinOrdenesDevuelveMapasVacios(t *testing.T) {
	db := startPostgres(t)
	analyticsDao := dao.NewAnalyticsDao(db)

	byStatus, err := analyticsDao.OrdersByStatus(t.Context())
	if err != nil {
		t.Fatalf("OrdersByStatus devolvió %v", err)
	}
	if byStatus == nil || len(byStatus) != 0 {
		t.Errorf("byStatus = %+v, se esperaba un mapa vacío", byStatus)
	}

	bySide, err := analyticsDao.OrdersBySide(t.Context())
	if err != nil {
		t.Fatalf("OrdersBySide devolvió %v", err)
	}
	if bySide == nil || len(bySide) != 0 {
		t.Errorf("bySide = %+v, se esperaba un mapa vacío", bySide)
	}
}

func TestAnalyticsSqlCreditsInCirculation(t *testing.T) {
	db := startPostgres(t)
	accountDao := dao.NewAccountDao(db)
	analyticsDao := dao.NewAnalyticsDao(db)

	userA := seedUser(t, db)
	userB := seedUser(t, db)

	if err := accountDao.Insert(t.Context(), nil, model.Account{UserID: userA, AvailableBalance: model.CreditsFromUnits(100)}); err != nil {
		t.Fatalf("Insert devolvió %v", err)
	}
	if err := accountDao.Insert(t.Context(), nil, model.Account{
		UserID: userB, AvailableBalance: model.CreditsFromUnits(50), ReservedBalance: model.CreditsFromUnits(25),
	}); err != nil {
		t.Fatalf("Insert devolvió %v", err)
	}

	total, err := analyticsDao.CreditsInCirculation(t.Context())
	if err != nil {
		t.Fatalf("CreditsInCirculation devolvió %v", err)
	}
	want := model.CreditsFromUnits(175)
	if total != want {
		t.Errorf("CreditsInCirculation = %d, se esperaba %d", total, want)
	}
}

func TestAnalyticsSqlActivePlayers(t *testing.T) {
	db := startPostgres(t)
	analyticsDao := dao.NewAnalyticsDao(db)

	seedPlayer(t, db)
	inactiveID := seedPlayer(t, db)
	if _, err := db.ExecContext(t.Context(), `UPDATE players SET active = FALSE WHERE id = $1`, inactiveID); err != nil {
		t.Fatalf("no se pudo desactivar el jugador: %v", err)
	}

	count, err := analyticsDao.ActivePlayers(t.Context())
	if err != nil {
		t.Fatalf("ActivePlayers devolvió %v", err)
	}
	if count != 1 {
		t.Errorf("ActivePlayers = %d, se esperaba 1", count)
	}
}

func TestAnalyticsSqlScoreDistribution(t *testing.T) {
	db := startPostgres(t)
	analyticsDao := dao.NewAnalyticsDao(db)

	seedPlayerScoreAtPercentile(t, db, seedPlayer(t, db), 0.05)
	seedPlayerScoreAtPercentile(t, db, seedPlayer(t, db), 0.55)
	seedPlayerScoreAtPercentile(t, db, seedPlayer(t, db), 1.0)

	distribution, err := analyticsDao.ScoreDistribution(t.Context(), model.AnalyticsScoreDistributionBuckets)
	if err != nil {
		t.Fatalf("ScoreDistribution devolvió %v", err)
	}
	if len(distribution) != model.AnalyticsScoreDistributionBuckets {
		t.Fatalf("len(distribution) = %d, se esperaba %d", len(distribution), model.AnalyticsScoreDistributionBuckets)
	}
	if distribution[0] != 1 {
		t.Errorf("balde 0 = %d, se esperaba 1 (percentile 0.05)", distribution[0])
	}
	if distribution[5] != 1 {
		t.Errorf("balde 5 = %d, se esperaba 1 (percentile 0.55)", distribution[5])
	}
	if distribution[9] != 1 {
		t.Errorf("balde 9 = %d, se esperaba 1 (percentile 1.0, achatado al último balde)", distribution[9])
	}
}

func TestAnalyticsSqlScoreDistributionSinScoresDevuelveCeros(t *testing.T) {
	db := startPostgres(t)
	analyticsDao := dao.NewAnalyticsDao(db)

	distribution, err := analyticsDao.ScoreDistribution(t.Context(), model.AnalyticsScoreDistributionBuckets)
	if err != nil {
		t.Fatalf("ScoreDistribution devolvió %v", err)
	}
	if len(distribution) != model.AnalyticsScoreDistributionBuckets {
		t.Fatalf("len(distribution) = %d, se esperaba %d", len(distribution), model.AnalyticsScoreDistributionBuckets)
	}
	for i, count := range distribution {
		if count != 0 {
			t.Errorf("balde %d = %d, se esperaba 0", i, count)
		}
	}
}

func TestAnalyticsSqlActiveStrategySinActivaciones(t *testing.T) {
	db := startPostgres(t)
	analyticsDao := dao.NewAnalyticsDao(db)

	_, found, err := analyticsDao.ActiveStrategy(t.Context())
	if err != nil {
		t.Fatalf("ActiveStrategy devolvió %v", err)
	}
	if found {
		t.Error("no debería haber una estrategia activa")
	}
}

func TestAnalyticsSqlActiveStrategyDevuelveLaMasReciente(t *testing.T) {
	db := startPostgres(t)
	activationDao := dao.NewStrategyActivationDao(db)
	analyticsDao := dao.NewAnalyticsDao(db)
	actorID := seedUser(t, db)

	if err := activationDao.Insert(t.Context(), model.StrategyActivation{StrategyID: 1, ActivatedBy: actorID}); err != nil {
		t.Fatalf("Insert devolvió %v", err)
	}
	if err := activationDao.Insert(t.Context(), model.StrategyActivation{StrategyID: 2, ActivatedBy: actorID}); err != nil {
		t.Fatalf("Insert devolvió %v", err)
	}

	activation, found, err := analyticsDao.ActiveStrategy(t.Context())
	if err != nil {
		t.Fatalf("ActiveStrategy devolvió %v", err)
	}
	if !found {
		t.Fatal("se esperaba una estrategia activa")
	}
	if activation.StrategyID != 2 {
		t.Errorf("StrategyID = %d, se esperaba 2", activation.StrategyID)
	}
}

func TestAnalyticsSqlLastSyncRuns(t *testing.T) {
	db := startPostgres(t)
	analyticsDao := dao.NewAnalyticsDao(db)
	actorID := seedUser(t, db)

	older := time.Now().Add(-48 * time.Hour)
	newer := time.Now().Add(-1 * time.Hour)

	seedSyncRun(t, db, model.SyncTypePlayers, older, actorID)
	seedSyncRun(t, db, model.SyncTypePlayers, newer, actorID)
	seedSyncRun(t, db, model.SyncTypeStatistics, older, actorID)

	summaries, err := analyticsDao.LastSyncRuns(t.Context())
	if err != nil {
		t.Fatalf("LastSyncRuns devolvió %v", err)
	}

	byType := make(map[model.SyncType]time.Time, len(summaries))
	for _, summary := range summaries {
		byType[summary.Type] = summary.LastRunAt
	}

	playersLast, ok := byType[model.SyncTypePlayers]
	if !ok {
		t.Fatal("falta el resumen de 'players'")
	}
	if !playersLast.After(older.Add(time.Hour)) {
		t.Errorf("LastRunAt de players = %v, se esperaba la corrida más nueva", playersLast)
	}

	statsLast, ok := byType[model.SyncTypeStatistics]
	if !ok {
		t.Fatal("falta el resumen de 'statistics'")
	}
	if statsLast.After(time.Now().Add(-24 * time.Hour)) {
		t.Errorf("LastRunAt de statistics = %v, se esperaba la corrida vieja", statsLast)
	}
}

func TestAnalyticsSql_NilDBHandling(t *testing.T) {
	analyticsDao := dao.NewAnalyticsDao(nil)
	ctx := context.Background()

	if _, err := analyticsDao.TradeVolume(ctx); err == nil {
		t.Error("expected error with nil db, got nil")
	}
	if _, err := analyticsDao.OrdersByStatus(ctx); err == nil {
		t.Error("expected error with nil db, got nil")
	}
	if _, err := analyticsDao.OrdersBySide(ctx); err == nil {
		t.Error("expected error with nil db, got nil")
	}
	if _, err := analyticsDao.CreditsInCirculation(ctx); err == nil {
		t.Error("expected error with nil db, got nil")
	}
	if _, err := analyticsDao.ActivePlayers(ctx); err == nil {
		t.Error("expected error with nil db, got nil")
	}
	if _, err := analyticsDao.ScoreDistribution(ctx, 10); err == nil {
		t.Error("expected error with nil db, got nil")
	}
	if _, _, err := analyticsDao.ActiveStrategy(ctx); err == nil {
		t.Error("expected error with nil db, got nil")
	}
	if _, err := analyticsDao.LastSyncRuns(ctx); err == nil {
		t.Error("expected error with nil db, got nil")
	}
}
