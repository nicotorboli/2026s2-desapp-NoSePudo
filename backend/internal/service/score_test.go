//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/dao"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/testutil"
)

const testStrategyID = 100

type scoreServiceFixture struct {
	svc         *service.ScoreService
	repos       *repository.Container
	marketMaker *service.MarketMakerService
	db          *sql.DB
	actorID     int64
}

func newScoreServiceFixture(t *testing.T) scoreServiceFixture {
	t.Helper()
	return newScoreServiceFixtureWith(t, false)
}

func newScoreServiceQuoteFixture(t *testing.T) scoreServiceFixture {
	t.Helper()
	return newScoreServiceFixtureWith(t, true)
}

func newScoreServiceFixtureWith(t *testing.T, withQuotes bool, extra ...service.ScoreOption) scoreServiceFixture {
	t.Helper()
	db := startStatisticsPostgres(t)
	daos := dao.NewContainer(db)
	repos := repository.NewContainer(db, daos)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	user, err := repos.User.Insert(t.Context(), model.User{
		Email:        "admin@nosepudo.ar",
		PasswordHash: "x",
		Privilege:    model.PrivilegeSuperuser,
		Active:       true,
	})
	if err != nil {
		t.Fatalf("no se pudo crear la cuenta: %v", err)
	}

	testutil.InsertStrategy(t, db, testutil.RatingStrategy(testStrategyID))

	strategies, err := repos.ScoringStrategy.List(t.Context())
	if err != nil {
		t.Fatalf("no se pudieron cargar las estrategias: %v", err)
	}
	registry := make(map[int]model.ScoringStrategy, len(strategies))
	for _, strategy := range strategies {
		registry[strategy.ID] = strategy
	}

	marketMaker := service.NewMarketMakerService(repos.Market, time.Now)

	options := make([]service.ScoreOption, 0, 2+len(extra))
	if withQuotes {
		options = append(options,
			service.WithScoreQuoteReader(repos.Market),
			service.WithScoreQuoteWriter(marketMaker),
		)
	}
	options = append(options, extra...)

	svc := service.NewScoreService(
		registry,
		repos.PlayerScore,
		repos.ScoreHistogram,
		repos.StrategyActivation,
		repos.LeagueCoefficient,
		repos.Player,
		repos.PlayerStatistics,
		logger,
		options...,
	)

	return scoreServiceFixture{
		svc:         svc,
		repos:       repos,
		marketMaker: marketMaker,
		db:          db,
		actorID:     user.ID,
	}
}

func newScoreServiceFixtureWithQuoteWriter(t *testing.T, writer service.QuoteWriter) scoreServiceFixture {
	t.Helper()
	return newScoreServiceFixtureWith(t, false, service.WithScoreQuoteWriter(writer))
}

func (f scoreServiceFixture) seedRatedPlayer(t *testing.T, name string, rating float64) int64 {
	t.Helper()
	return f.seedRatedPlayerAt(t, name, "Midfielder", rating)
}

func (f scoreServiceFixture) seedRatedPlayerAt(t *testing.T, name, position string, rating float64) int64 {
	t.Helper()
	serviceSeedSeq++

	var playerID int64
	if err := f.db.QueryRowContext(t.Context(),
		`INSERT INTO players (external_id, name, club_name, league_name, league_code, position)
		 VALUES ($1, $2, 'Arsenal', 'Premier League', 'PL', $3) RETURNING id`,
		serviceSeedSeq, name, position).Scan(&playerID); err != nil {
		t.Fatalf("no se pudo sembrar un jugador: %v", err)
	}
	if _, err := f.db.ExecContext(t.Context(),
		`INSERT INTO player_statistics (player_id, goals, assists, shots, key_passes, dribbles, tackles, interceptions, fouls, clears, blocks, was_dribbled, rating)
		 VALUES ($1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, $2)`,
		playerID, rating); err != nil {
		t.Fatalf("no se pudo sembrar estadísticas: %v", err)
	}

	return playerID
}

func (f scoreServiceFixture) seedPlayerWithoutStatistics(t *testing.T, name string) int64 {
	t.Helper()
	serviceSeedSeq++

	var playerID int64
	if err := f.db.QueryRowContext(t.Context(),
		`INSERT INTO players (external_id, name, club_name, league_name, league_code, position)
		 VALUES ($1, $2, 'Arsenal', 'Premier League', 'PL', 'Midfielder') RETURNING id`,
		serviceSeedSeq, name).Scan(&playerID); err != nil {
		t.Fatalf("no se pudo sembrar un jugador sin estadísticas: %v", err)
	}

	return playerID
}

func TestScoreServiceRecalculatePersistsPercentile(t *testing.T) {
	f := newScoreServiceFixture(t)
	high := f.seedRatedPlayer(t, "Alto", 8.0)
	low := f.seedRatedPlayer(t, "Bajo", 6.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	highScore, err := f.svc.GetScore(t.Context(), high)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}
	if highScore.Percentile != 0.75 {
		t.Errorf("percentil del alto = %v, want 0.75", highScore.Percentile)
	}

	lowScore, err := f.svc.GetScore(t.Context(), low)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}
	if lowScore.Percentile != 0.25 {
		t.Errorf("percentil del bajo = %v, want 0.25", lowScore.Percentile)
	}
}

func TestScoreServiceRecalculateIsIdempotent(t *testing.T) {
	f := newScoreServiceFixture(t)
	f.seedRatedPlayer(t, "Uno", 7.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("la segunda ActivateStrategy devolvió error: %v", err)
	}

	var count int
	if err := f.db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM player_scores WHERE strategy_id = $1`, testStrategyID).Scan(&count); err != nil {
		t.Fatalf("no se pudo contar los scores: %v", err)
	}
	if count != 1 {
		t.Errorf("scores de la estrategia %d = %d, want 1", testStrategyID, count)
	}
}

func TestScoreServiceApplyLeagueCoefficientOnRead(t *testing.T) {
	f := newScoreServiceFixture(t)
	playerID := f.seedRatedPlayer(t, "Uno", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}
	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 0.5, f.actorID); err != nil {
		t.Fatalf("SetLeagueCoefficient devolvió error: %v", err)
	}

	score, err := f.svc.GetScore(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}
	if score.LeagueCoefficient != 0.5 || score.Score != score.Percentile*0.5 {
		t.Errorf("coef = %v, score = %v (percentile = %v)", score.LeagueCoefficient, score.Score, score.Percentile)
	}
}

func TestScoreServiceAppliesUnknownPositionDiscount(t *testing.T) {
	f := newScoreServiceFixture(t)
	playerID := f.seedRatedPlayerAt(t, "Desconocido", "Unknown", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	score, err := f.svc.GetScore(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}

	want := score.Percentile * score.LeagueCoefficient * model.UnknownPositionDiscount
	if score.Score != want {
		t.Errorf("score = %v, want %v (percentil %v, coef %v, descuento %v)",
			score.Score, want, score.Percentile, score.LeagueCoefficient, model.UnknownPositionDiscount)
	}
}

func TestScoreServiceActivateUnknownStrategy(t *testing.T) {
	f := newScoreServiceFixture(t)

	if err := f.svc.ActivateStrategy(t.Context(), 999, f.actorID); err == nil {
		t.Fatal("ActivateStrategy con id desconocido no devolvió error")
	}
}

func TestScoreServiceRejectsNonPositiveCoefficient(t *testing.T) {
	f := newScoreServiceFixture(t)

	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 0, f.actorID); err == nil {
		t.Fatal("SetLeagueCoefficient con 0 no devolvió error")
	}
}

func TestScoreServiceGetScoreForPlayerWithoutScore(t *testing.T) {
	f := newScoreServiceFixture(t)
	playerID := f.seedRatedPlayer(t, "SinScore", 7.0)

	if _, err := f.svc.GetScore(t.Context(), playerID); !errors.Is(err, service.ErrScoreNotFound) {
		t.Fatalf("GetScore devolvió %v, want ErrScoreNotFound", err)
	}
}

func TestScoreServiceListRankingOrdersByScore(t *testing.T) {
	f := newScoreServiceFixture(t)
	f.seedRatedPlayer(t, "Bajo", 6.0)
	f.seedRatedPlayer(t, "Alto", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	ranking, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking devolvió error: %v", err)
	}
	if len(ranking.Items) != 2 {
		t.Fatalf("items = %d, se esperaban 2", len(ranking.Items))
	}
	if ranking.Items[0].Name != "Alto" || ranking.Items[1].Name != "Bajo" {
		t.Errorf("orden = %q, %q; se esperaba Alto, Bajo", ranking.Items[0].Name, ranking.Items[1].Name)
	}
	if ranking.Items[0].Score == nil || ranking.Items[1].Score == nil {
		t.Fatal("se esperaban scores no nulos")
	}
	if *ranking.Items[0].Score <= *ranking.Items[1].Score {
		t.Errorf("scores desordenados: %v, %v", *ranking.Items[0].Score, *ranking.Items[1].Score)
	}
}

func TestScoreServiceListRankingSortsMissingScoresLast(t *testing.T) {
	f := newScoreServiceFixture(t)
	f.seedRatedPlayer(t, "ConScore", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	f.seedRatedPlayer(t, "SinScore", 9.0)

	ranking, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking devolvió error: %v", err)
	}
	if len(ranking.Items) != 2 {
		t.Fatalf("items = %d, se esperaban 2", len(ranking.Items))
	}
	if ranking.Items[0].Name != "ConScore" || ranking.Items[1].Name != "SinScore" {
		t.Errorf("orden = %q, %q; se esperaba ConScore, SinScore", ranking.Items[0].Name, ranking.Items[1].Name)
	}
	if ranking.Items[1].Score != nil {
		t.Errorf("el jugador sin score debería quedar al final con nil")
	}
}

func TestScoreServiceEnsureDefaultActivationIsIdempotentAndRespectsOperatorChoice(t *testing.T) {
	f := newScoreServiceFixture(t)

	if err := f.svc.EnsureDefaultActivation(t.Context(), f.actorID); err != nil {
		t.Fatalf("EnsureDefaultActivation devolvió error: %v", err)
	}

	active, found, err := f.svc.ActiveStrategy(t.Context())
	if err != nil {
		t.Fatalf("ActiveStrategy devolvió error: %v", err)
	}
	if !found || active.ID != 1 {
		t.Fatalf("la estrategia activa por defecto debería ser 1, obtuve %+v (found=%v)", active, found)
	}

	if ensureErr := f.svc.EnsureDefaultActivation(t.Context(), f.actorID); ensureErr != nil {
		t.Fatalf("el segundo EnsureDefaultActivation devolvió error: %v", ensureErr)
	}

	active, _, err = f.svc.ActiveStrategy(t.Context())
	if err != nil {
		t.Fatalf("ActiveStrategy después del segundo ensure: %v", err)
	}
	if active.ID != 1 {
		t.Errorf("el segundo ensure cambió la estrategia activa a %d", active.ID)
	}

	if activateErr := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); activateErr != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", activateErr)
	}
	if ensureErr := f.svc.EnsureDefaultActivation(t.Context(), f.actorID); ensureErr != nil {
		t.Fatalf("EnsureDefaultActivation después de una activación manual: %v", ensureErr)
	}

	active, _, err = f.svc.ActiveStrategy(t.Context())
	if err != nil {
		t.Fatalf("ActiveStrategy final: %v", err)
	}
	if active.ID != testStrategyID {
		t.Errorf("EnsureDefaultActivation pisó la elección del operador: %d", active.ID)
	}
}

func TestScoreServiceRecalculateRegistraUnaCotizacionPorScore(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "Cotizado", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	quotes, err := f.repos.Market.QuoteHistory(t.Context(), playerID)
	if err != nil {
		t.Fatalf("QuoteHistory devolvió error: %v", err)
	}
	if len(quotes) != 1 {
		t.Fatalf("se registraron %d cotizaciones, se esperaba 1", len(quotes))
	}
	if quotes[0].ScoreID == nil {
		t.Fatal("la cotización no quedó ligada al score")
	}

	score, err := f.svc.GetScore(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}
	if expected := model.DefaultPricePolicy().Price(score.Score); quotes[0].Price != expected {
		t.Errorf("el precio cotizado es %d, se esperaba %d", quotes[0].Price, expected)
	}
}

func TestScoreServiceRecalcularNoDuplicaLasCotizaciones(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "Uno", 7.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("la primera ActivateStrategy devolvió error: %v", err)
	}
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("la segunda ActivateStrategy devolvió error: %v", err)
	}

	quotes, err := f.repos.Market.QuoteHistory(t.Context(), playerID)
	if err != nil {
		t.Fatalf("QuoteHistory devolvió error: %v", err)
	}
	if len(quotes) != 1 {
		t.Errorf("se registraron %d cotizaciones, se esperaba 1: recalcular no duplica", len(quotes))
	}
}

func TestScoreServiceGetPriceAtReconstruyeElPrecio(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "Precio", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	price, err := f.svc.GetPriceAt(t.Context(), playerID, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatalf("GetPriceAt devolvió error: %v", err)
	}

	score, err := f.svc.GetScore(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}
	if expected := dto.CreditsADecimal(model.DefaultPricePolicy().Price(score.Score)); price.Price != expected {
		t.Errorf("price = %q, se esperaba %q", price.Price, expected)
	}
	if price.PlayerID != playerID {
		t.Errorf("playerId = %d, se esperaba %d", price.PlayerID, playerID)
	}
}

func TestScoreServiceGetPriceAtAplicaElCoeficienteHistorico(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "Coeficiente", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}
	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 0.5, f.actorID); err != nil {
		t.Fatalf("SetLeagueCoefficient devolvió error: %v", err)
	}

	price, err := f.svc.GetPriceAt(t.Context(), playerID, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatalf("GetPriceAt devolvió error: %v", err)
	}
	if price.LeagueCoefficient != 0.5 {
		t.Errorf("leagueCoefficient = %v, se esperaba 0.5", price.LeagueCoefficient)
	}

	score, err := f.svc.GetScore(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}
	if expected := dto.CreditsADecimal(model.DefaultPricePolicy().Price(score.Score)); price.Price != expected {
		t.Errorf("price = %q, se esperaba %q", price.Price, expected)
	}
}

func TestScoreServiceGetPriceAtSinScore(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "SinScore", 7.0)

	if _, err := f.svc.GetPriceAt(t.Context(), playerID, time.Now()); !errors.Is(err, service.ErrScoreNotFound) {
		t.Fatalf("GetPriceAt devolvió %v, se esperaba ErrScoreNotFound", err)
	}
}

func TestScoreServiceGetPriceAtConFechaFuturaUsaElUltimoScore(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "Futuro", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	ahora, err := f.svc.GetPriceAt(t.Context(), playerID, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatalf("GetPriceAt(ahora) devolvió error: %v", err)
	}
	futuro, err := f.svc.GetPriceAt(t.Context(), playerID, time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("GetPriceAt(futuro) devolvió error: %v", err)
	}
	if ahora.Price != futuro.Price {
		t.Errorf("el precio futuro %q no coincide con el actual %q", futuro.Price, ahora.Price)
	}
}

func TestScoreServiceGetQuoteHistoryDevuelveLasCotizaciones(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "Historial", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	quotes, err := f.svc.GetQuoteHistory(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetQuoteHistory devolvió error: %v", err)
	}
	if len(quotes) != 1 {
		t.Fatalf("GetQuoteHistory devolvió %d cotizaciones, se esperaba 1", len(quotes))
	}
	if quotes[0].Price == "" || quotes[0].CreatedAt == "" {
		t.Errorf("la cotización quedó incompleta: %+v", quotes[0])
	}
	if quotes[0].Strategy != "test-rating" {
		t.Errorf("la estrategia es %q, se esperaba test-rating", quotes[0].Strategy)
	}
}

func TestScoreServiceGetQuoteHistorySinCotizacionesDevuelveVacio(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "SinCotizacion", 7.0)

	quotes, err := f.svc.GetQuoteHistory(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetQuoteHistory devolvió error: %v", err)
	}
	if len(quotes) != 0 {
		t.Errorf("GetQuoteHistory devolvió %d cotizaciones, se esperaba vacío", len(quotes))
	}
}

func TestScoreServiceGetQuoteHistoryJugadorInexistente(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)

	if _, err := f.svc.GetQuoteHistory(t.Context(), 999999); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("GetQuoteHistory devolvió %v, se esperaba ErrNotFound", err)
	}
}

func TestScoreServiceListRankingIncluyeElPrecio(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	conPrecio := f.seedRatedPlayer(t, "ConPrecio", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	f.seedRatedPlayer(t, "SinPrecio", 9.0)

	ranking, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking devolvió error: %v", err)
	}

	for _, item := range ranking.Items {
		if item.ID == conPrecio {
			if item.Price == nil {
				t.Error("el jugador con score no trae precio")
			}
			continue
		}
		if item.Price != nil {
			t.Errorf("el jugador sin cotización trae precio %q", *item.Price)
		}
	}
}

type recordingQuoteWriter struct {
	calls  [][]service.ScoreQuote
	single []service.ScoreQuote
}

func (w *recordingQuoteWriter) RecordScoreQuote(_ context.Context, playerID int64, score float64, scoreID *int64, strategyName string) error {
	w.single = append(w.single, service.ScoreQuote{
		ScoreID:  scoreID,
		Strategy: strategyName,
		PlayerID: playerID,
		Score:    score,
	})
	return nil
}

func (w *recordingQuoteWriter) RecordScoreQuotes(_ context.Context, quotes []service.ScoreQuote) error {
	w.calls = append(w.calls, append([]service.ScoreQuote(nil), quotes...))
	return nil
}

func (w *recordingQuoteWriter) reset() {
	w.calls = nil
	w.single = nil
}

func TestScoreServiceSetLeagueCoefficientRefrescaLasCotizaciones(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayerAt(t, "Coeficiente", "Midfielder", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	score, err := f.svc.GetScore(t.Context(), playerID)
	if err != nil {
		t.Fatalf("GetScore devolvió error: %v", err)
	}

	if setErr := f.svc.SetLeagueCoefficient(t.Context(), "PL", 0.5, f.actorID); setErr != nil {
		t.Fatalf("SetLeagueCoefficient devolvió error: %v", setErr)
	}

	quotes, err := f.repos.Market.QuoteHistory(t.Context(), playerID)
	if err != nil {
		t.Fatalf("QuoteHistory devolvió error: %v", err)
	}
	if len(quotes) != 2 {
		t.Fatalf("se registraron %d cotizaciones, se esperaban 2", len(quotes))
	}
	if quotes[0].ScoreID != nil {
		t.Error("la cotización actualizada no debería quedar ligada a un score")
	}
	if quotes[1].ScoreID == nil {
		t.Error("la cotización original debería quedar ligada al score")
	}

	expected := model.DefaultPricePolicy().Price(score.Percentile * 0.5 * model.PositionDiscount("Midfielder"))
	if quotes[0].Price != expected {
		t.Errorf("el precio actualizado es %d, se esperaba %d", quotes[0].Price, expected)
	}
	if quotes[0].Strategy != "test-rating" {
		t.Errorf("la estrategia es %q, se esperaba test-rating", quotes[0].Strategy)
	}
}

func TestScoreServiceSetLeagueCoefficientSinEstrategiaActivaNoCotiza(t *testing.T) {
	f := newScoreServiceQuoteFixture(t)
	playerID := f.seedRatedPlayer(t, "SinEstrategia", 8.0)

	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 0.8, f.actorID); err != nil {
		t.Fatalf("SetLeagueCoefficient devolvió error: %v", err)
	}

	quotes, err := f.repos.Market.QuoteHistory(t.Context(), playerID)
	if err != nil {
		t.Fatalf("QuoteHistory devolvió error: %v", err)
	}
	if len(quotes) != 0 {
		t.Errorf("se registraron %d cotizaciones sin estrategia activa, se esperaba ninguna", len(quotes))
	}

	coefficient, found, err := f.svc.GetLeagueCoefficient(t.Context(), "PL")
	if err != nil {
		t.Fatalf("GetLeagueCoefficient devolvió error: %v", err)
	}
	if !found || coefficient.Coefficient != 0.8 {
		t.Errorf("coeficiente = %v (found=%v), se esperaba 0.8", coefficient.Coefficient, found)
	}
}

func TestScoreServiceSetLeagueCoefficientSinEscritorNoFalla(t *testing.T) {
	f := newScoreServiceFixture(t)

	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 0.5, f.actorID); err != nil {
		t.Fatalf("SetLeagueCoefficient devolvió error: %v", err)
	}

	coefficient, found, err := f.svc.GetLeagueCoefficient(t.Context(), "PL")
	if err != nil {
		t.Fatalf("GetLeagueCoefficient devolvió error: %v", err)
	}
	if !found || coefficient.Coefficient != 0.5 {
		t.Errorf("coeficiente = %v (found=%v), se esperaba 0.5", coefficient.Coefficient, found)
	}
}

func TestScoreServiceSetLeagueCoefficientUsaElEscritorPorLotes(t *testing.T) {
	writer := &recordingQuoteWriter{}
	f := newScoreServiceFixtureWithQuoteWriter(t, writer)
	alto := f.seedRatedPlayer(t, "Alto", 8.0)
	bajo := f.seedRatedPlayer(t, "Bajo", 6.0)
	f.seedPlayerWithoutStatistics(t, "SinEstadisticas")

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	writer.reset()

	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 0.5, f.actorID); err != nil {
		t.Fatalf("SetLeagueCoefficient devolvió error: %v", err)
	}

	calls := writer.calls
	if len(calls) != 1 {
		t.Fatalf("RecordScoreQuotes se llamó %d veces, se esperaba 1", len(calls))
	}
	if len(calls[0]) != 2 {
		t.Fatalf("se cotizaron %d jugadores, se esperaban 2", len(calls[0]))
	}
	if len(writer.single) != 0 {
		t.Errorf("se llamó %d veces a RecordScoreQuote individual, se esperaba ninguna", len(writer.single))
	}

	quoted := make(map[int64]service.ScoreQuote, len(calls[0]))
	for _, quote := range calls[0] {
		quoted[quote.PlayerID] = quote
	}
	for _, playerID := range []int64{alto, bajo} {
		quote, ok := quoted[playerID]
		if !ok {
			t.Fatalf("el jugador %d no fue cotizado", playerID)
		}
		if quote.ScoreID != nil {
			t.Errorf("la cotización del jugador %d no debería quedar ligada a un score", playerID)
		}
		if quote.Strategy != "test-rating" {
			t.Errorf("la estrategia del jugador %d es %q, se esperaba test-rating", playerID, quote.Strategy)
		}
	}
}

func TestScoreServiceActivateStrategyUsaElEscritorPorLotes(t *testing.T) {
	writer := &recordingQuoteWriter{}
	f := newScoreServiceFixtureWithQuoteWriter(t, writer)
	f.seedRatedPlayer(t, "Uno", 8.0)
	f.seedRatedPlayer(t, "Dos", 6.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	calls := writer.calls
	if len(calls) != 1 {
		t.Fatalf("RecordScoreQuotes se llamó %d veces, se esperaba 1", len(calls))
	}
	if len(calls[0]) != 2 {
		t.Fatalf("se cotizaron %d scores, se esperaban 2", len(calls[0]))
	}
	if len(writer.single) != 0 {
		t.Errorf("se llamó %d veces a RecordScoreQuote individual, se esperaba ninguna", len(writer.single))
	}
	for _, quote := range calls[0] {
		if quote.ScoreID == nil {
			t.Errorf("la cotización del jugador %d no quedó ligada al score", quote.PlayerID)
		}
		if quote.Strategy != "test-rating" {
			t.Errorf("la estrategia del jugador %d es %q, se esperaba test-rating", quote.PlayerID, quote.Strategy)
		}
	}
}

// --- RankingCache: integración con ScoreService ---

var errForcedQuoteFailure = errors.New("forced failure for test")

// countingFailingQuoteWriter tiene éxito en su primera llamada y falla en
// todas las siguientes. Sirve para simular una escritura parcial: la
// activación inicial cotiza bien, y un refresh posterior (p. ej. por un
// cambio de coeficiente) falla después de que el coeficiente ya se persistió.
type countingFailingQuoteWriter struct {
	calls int
}

func (w *countingFailingQuoteWriter) RecordScoreQuote(_ context.Context, playerID int64, score float64, scoreID *int64, strategyName string) error {
	return nil
}

func (w *countingFailingQuoteWriter) RecordScoreQuotes(_ context.Context, quotes []service.ScoreQuote) error {
	w.calls++
	if w.calls > 1 {
		return errForcedQuoteFailure
	}
	return nil
}

func TestScoreServiceListRanking_CacheHitServesStaleDataUntilInvalidated(t *testing.T) {
	cache := service.NewRankingCache(time.Minute, 10)
	f := newScoreServiceFixtureWith(t, false, service.WithScoreRankingCache(cache))

	playerID := f.seedRatedPlayer(t, "Antes", 8.0)
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	first, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking (miss) devolvió error: %v", err)
	}
	if len(first.Items) != 1 || first.Items[0].Name != "Antes" {
		t.Fatalf("resultado inesperado del primer ListRanking: %+v", first)
	}

	// Cambio directo en la base, sin pasar por ningún BeginMutation: si el
	// cache estuviera leyendo fresco, lo vería; si está sirviendo un hit, no.
	if _, updateErr := f.db.ExecContext(t.Context(), `UPDATE players SET name = 'Despues' WHERE id = $1`, playerID); updateErr != nil {
		t.Fatalf("no se pudo actualizar el nombre directamente: %v", updateErr)
	}

	second, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking (hit esperado) devolvió error: %v", err)
	}
	if second.Items[0].Name != "Antes" {
		t.Fatalf("se esperaba un cache hit sirviendo el nombre viejo, got %q", second.Items[0].Name)
	}

	// BeginMutation/EndMutation son la API pública de invalidación: no hace
	// falta ninguna escritura real de dominio para forzar un miss.
	cache.BeginMutation()
	cache.EndMutation()

	third, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking (miss tras invalidar) devolvió error: %v", err)
	}
	if third.Items[0].Name != "Despues" {
		t.Fatalf("tras invalidar se esperaba el nombre nuevo, got %q", third.Items[0].Name)
	}
}

func TestScoreServiceListRanking_DistinctFiltersDoNotShareCacheEntries(t *testing.T) {
	cache := service.NewRankingCache(time.Minute, 10)
	f := newScoreServiceFixtureWith(t, false, service.WithScoreRankingCache(cache))

	f.seedRatedPlayer(t, "Jugador", 8.0)
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	byName, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "name", 0)
	if err != nil {
		t.Fatalf("ListRanking (name) devolvió error: %v", err)
	}
	byScore, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking (score_desc) devolvió error: %v", err)
	}

	if len(byName.Items) != 1 || len(byScore.Items) != 1 {
		t.Fatalf("se esperaba un item en cada orden, got %d y %d", len(byName.Items), len(byScore.Items))
	}
}

func TestScoreServiceActivateStrategy_InvalidatesCacheOnReactivation(t *testing.T) {
	cache := service.NewRankingCache(time.Minute, 10)
	f := newScoreServiceFixtureWith(t, false, service.WithScoreRankingCache(cache))

	playerID := f.seedRatedPlayer(t, "Antes", 8.0)
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("primera ActivateStrategy devolvió error: %v", err)
	}

	if _, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0); err != nil {
		t.Fatalf("ListRanking (miss) devolvió error: %v", err)
	}

	if _, err := f.db.ExecContext(t.Context(), `UPDATE players SET name = 'Despues' WHERE id = $1`, playerID); err != nil {
		t.Fatalf("no se pudo actualizar el nombre directamente: %v", err)
	}

	// Reactivar la MISMA estrategia: la clave del cache no cambia, así que
	// sólo la invalidación explícita de ActivateStrategy puede forzar el miss.
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("segunda ActivateStrategy devolvió error: %v", err)
	}

	ranking, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking tras reactivar devolvió error: %v", err)
	}
	if ranking.Items[0].Name != "Despues" {
		t.Fatalf("ActivateStrategy debería haber invalidado el cache, got %q", ranking.Items[0].Name)
	}
}

func TestScoreServiceSetLeagueCoefficient_InvalidatesCacheOnChange(t *testing.T) {
	cache := service.NewRankingCache(time.Minute, 10)
	f := newScoreServiceFixtureWith(t, false, service.WithScoreRankingCache(cache))

	playerID := f.seedRatedPlayer(t, "Antes", 8.0)
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	if _, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0); err != nil {
		t.Fatalf("ListRanking (miss) devolvió error: %v", err)
	}

	if _, err := f.db.ExecContext(t.Context(), `UPDATE players SET name = 'Despues' WHERE id = $1`, playerID); err != nil {
		t.Fatalf("no se pudo actualizar el nombre directamente: %v", err)
	}

	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 1.5, f.actorID); err != nil {
		t.Fatalf("SetLeagueCoefficient devolvió error: %v", err)
	}

	ranking, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking tras el cambio de coeficiente devolvió error: %v", err)
	}
	if ranking.Items[0].Name != "Despues" {
		t.Fatalf("SetLeagueCoefficient debería haber invalidado el cache, got %q", ranking.Items[0].Name)
	}
}

func TestScoreServiceSetLeagueCoefficient_InvalidatesCacheEvenOnPartialRefreshError(t *testing.T) {
	cache := service.NewRankingCache(time.Minute, 10)
	writer := &countingFailingQuoteWriter{}
	f := newScoreServiceFixtureWith(t, false, service.WithScoreRankingCache(cache), service.WithScoreQuoteWriter(writer))

	playerID := f.seedRatedPlayer(t, "Antes", 8.0)
	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	if _, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0); err != nil {
		t.Fatalf("ListRanking (miss) devolvió error: %v", err)
	}

	if _, err := f.db.ExecContext(t.Context(), `UPDATE players SET name = 'Despues' WHERE id = $1`, playerID); err != nil {
		t.Fatalf("no se pudo actualizar el nombre directamente: %v", err)
	}

	if err := f.svc.SetLeagueCoefficient(t.Context(), "PL", 1.5, f.actorID); !errors.Is(err, errForcedQuoteFailure) {
		t.Fatalf("se esperaba que el refresh de quotes fallara, got %v", err)
	}

	ranking, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking tras el error parcial devolvió error: %v", err)
	}
	if ranking.Items[0].Name != "Despues" {
		t.Fatalf("la invalidación debería correr aunque el refresh haya fallado parcialmente, got %q", ranking.Items[0].Name)
	}
}

func TestScoreServiceListRanking_ConstructedWithoutRankingCacheOptionStillWorks(t *testing.T) {
	// Sin WithScoreRankingCache: el default deshabilitado (NewRankingCache(0,
	// 0)) tiene que seguir siendo seguro de usar, igual que cualquier test
	// existente que construye el service sin conocer el cache.
	f := newScoreServiceFixture(t)
	f.seedRatedPlayer(t, "Jugador", 8.0)

	if err := f.svc.ActivateStrategy(t.Context(), testStrategyID, f.actorID); err != nil {
		t.Fatalf("ActivateStrategy devolvió error: %v", err)
	}

	ranking, err := f.svc.ListRanking(t.Context(), dto.PlayerFilterDTO{Limit: 25}, "score_desc", 0)
	if err != nil {
		t.Fatalf("ListRanking devolvió error: %v", err)
	}
	if len(ranking.Items) != 1 {
		t.Fatalf("items = %d, se esperaba 1", len(ranking.Items))
	}
}
