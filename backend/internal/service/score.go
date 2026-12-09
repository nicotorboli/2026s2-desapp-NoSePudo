package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
)

var ErrScoreNotFound = errors.New("player score not found")

const scoreMaxPlayersPerLeague = 10000

const rankingMaxPlayers = 50000

// defaultStrategyID es la estrategia que queda activa cuando el servidor
// arranca sin ninguna activación previa.
const defaultStrategyID = 1

type ScoreRepository interface {
	Save(ctx context.Context, scores []model.PlayerScore) error
	HasScoreFor(ctx context.Context, playerID int64, strategyID int, statisticsID int64) (bool, error)
	History(ctx context.Context, playerID int64) ([]model.PlayerScore, error)
	LatestPercentiles(ctx context.Context, playerIDs []int64, strategyID ...int) (map[int64]float64, error)
}

type HistogramRepository interface {
	Save(ctx context.Context, h model.ScoreHistogram) (int64, error)
	Get(ctx context.Context, scope model.ScoreScope) (model.ScoreHistogram, error)
}

type StrategyActivationRepository interface {
	Activate(ctx context.Context, strategyID int, actorID int64) error
	Active(ctx context.Context) (model.StrategyActivation, bool, error)
}

type LeagueCoefficientRepository interface {
	Set(ctx context.Context, leagueCode string, coefficient float64, actorID int64) error
	Current(ctx context.Context, leagueCode string) (model.LeagueCoefficient, bool, error)
	AtOrBefore(ctx context.Context, leagueCode string, at time.Time) (model.LeagueCoefficient, bool, error)
}

type QuoteReader interface {
	LatestPrices(ctx context.Context, playerIDs []int64) (map[int64]model.Credits, error)
	QuoteHistory(ctx context.Context, playerID int64) ([]model.PlayerQuote, error)
}

type QuoteWriter interface {
	RecordScoreQuote(ctx context.Context, playerID int64, score float64, scoreID *int64, strategyName string) error
	RecordScoreQuotes(ctx context.Context, quotes []ScoreQuote) error
}

type ScoreOption func(*ScoreService)

func WithScoreQuoteReader(reader QuoteReader) ScoreOption {
	return func(s *ScoreService) {
		s.quotes = reader
	}
}

func WithScoreQuoteWriter(writer QuoteWriter) ScoreOption {
	return func(s *ScoreService) {
		s.quoteWriter = writer
	}
}

// WithScoreMetrics cablea el recorder de métricas de dominio. Pasar nil deja
// el no-op por defecto: así ningún test ni construcción existente tiene que
// cambiar para seguir compilando.
func WithScoreMetrics(metricsRecorder MetricsRecorder) ScoreOption {
	return func(s *ScoreService) {
		if metricsRecorder == nil {
			return
		}
		s.metrics = metricsRecorder
	}
}

// WithScoreRankingCache cablea la instancia compartida de RankingCache.
// Pasar nil deja el cache deshabilitado por defecto (NewRankingCache(0, 0):
// nunca guarda nada, pero sigue siendo seguro llamarlo), así ningún test ni
// construcción existente tiene que cambiar para seguir compilando.
func WithScoreRankingCache(cache *RankingCache) ScoreOption {
	return func(s *ScoreService) {
		if cache == nil {
			return
		}
		s.rankingCache = cache
	}
}

type ScoreService struct {
	strategies    map[int]model.ScoringStrategy
	scores        ScoreRepository
	histograms    HistogramRepository
	activations   StrategyActivationRepository
	coefficients  LeagueCoefficientRepository
	players       PlayerRepository
	statistics    PlayerStatisticsRepository
	logger        *slog.Logger
	quotes        QuoteReader
	quoteWriter   QuoteWriter
	metrics       MetricsRecorder
	rankingCache  *RankingCache
	coefficientMu sync.Mutex
}

func NewScoreService(
	strategies map[int]model.ScoringStrategy,
	scores ScoreRepository,
	histograms HistogramRepository,
	activations StrategyActivationRepository,
	coefficients LeagueCoefficientRepository,
	players PlayerRepository,
	statistics PlayerStatisticsRepository,
	logger *slog.Logger,
	options ...ScoreOption,
) *ScoreService {
	service := &ScoreService{
		strategies:   strategies,
		scores:       scores,
		histograms:   histograms,
		activations:  activations,
		coefficients: coefficients,
		players:      players,
		statistics:   statistics,
		logger:       logger,
		metrics:      noopMetricsRecorder{},
		rankingCache: NewRankingCache(0, 0),
	}

	for _, option := range options {
		option(service)
	}

	return service
}

func (s *ScoreService) ListStrategies() []dto.ScoringStrategyResponse {
	strategies := make([]dto.ScoringStrategyResponse, 0, len(s.strategies))
	for _, strategy := range s.strategies {
		strategies = append(strategies, dto.ScoringStrategyResponse{
			ID:      strategy.ID,
			Name:    strategy.Name,
			Alpha:   strategy.Alpha,
			Weights: strategy.Weights,
		})
	}
	sort.Slice(strategies, func(i, j int) bool { return strategies[i].ID < strategies[j].ID })
	return strategies
}

func (s *ScoreService) ActiveStrategy(ctx context.Context) (dto.ActiveStrategyResponse, bool, error) {
	activation, found, err := s.activations.Active(ctx)
	if err != nil {
		return dto.ActiveStrategyResponse{}, false, fmt.Errorf("get active strategy: %w", err)
	}
	if !found {
		return dto.ActiveStrategyResponse{}, false, nil
	}
	return dto.ActiveStrategyResponse{ID: activation.StrategyID, Name: s.strategyName(activation.StrategyID)}, true, nil
}

func (s *ScoreService) ActivateStrategy(ctx context.Context, strategyID int, actorID int64) error {
	if _, ok := s.strategies[strategyID]; !ok {
		return fmt.Errorf("unknown scoring strategy %d", strategyID)
	}

	s.rankingCache.BeginMutation()
	defer s.rankingCache.EndMutation()

	if err := s.activations.Activate(ctx, strategyID, actorID); err != nil {
		return err
	}

	page, err := s.players.ListPlayers(ctx, model.PlayerFilter{Limit: scoreMaxPlayersPerLeague})
	if err != nil {
		return fmt.Errorf("list players: %w", err)
	}

	return s.recalculate(ctx, strategyID, page.Items)
}

// EnsureDefaultActivation activa la estrategia por defecto solo si todavía no
// hay ninguna activación. Es idempotente: no pisa una elección del operador en
// reinicios posteriores.
func (s *ScoreService) EnsureDefaultActivation(ctx context.Context, actorID int64) error {
	_, found, err := s.activations.Active(ctx)
	if err != nil {
		return fmt.Errorf("check active strategy: %w", err)
	}
	if found {
		return nil
	}

	return s.ActivateStrategy(ctx, defaultStrategyID, actorID)
}

func (s *ScoreService) SetLeagueCoefficient(ctx context.Context, leagueCode string, coefficient float64, actorID int64) error {
	if coefficient <= 0 {
		return fmt.Errorf("league coefficient must be positive")
	}

	s.coefficientMu.Lock()
	defer s.coefficientMu.Unlock()

	s.rankingCache.BeginMutation()
	defer s.rankingCache.EndMutation()

	if err := s.coefficients.Set(ctx, leagueCode, coefficient, actorID); err != nil {
		return err
	}

	return s.refreshLeagueQuotes(ctx, leagueCode, coefficient)
}

func (s *ScoreService) refreshLeagueQuotes(ctx context.Context, leagueCode string, coefficient float64) error {
	if s.quoteWriter == nil {
		return nil
	}

	activation, found, err := s.activations.Active(ctx)
	if err != nil {
		return fmt.Errorf("get active strategy: %w", err)
	}
	if !found {
		return nil
	}

	page, err := s.players.ListPlayers(ctx, model.PlayerFilter{League: leagueCode, Limit: scoreMaxPlayersPerLeague})
	if err != nil {
		return fmt.Errorf("list players for league %s: %w", leagueCode, err)
	}

	ids := make([]int64, len(page.Items))
	for i, player := range page.Items {
		ids[i] = player.ID
	}

	percentiles, err := s.scores.LatestPercentiles(ctx, ids, activation.StrategyID)
	if err != nil {
		return fmt.Errorf("load latest percentiles: %w", err)
	}

	strategy := s.strategyName(activation.StrategyID)
	quotes := make([]ScoreQuote, 0, len(page.Items))
	for _, player := range page.Items {
		percentile, ok := percentiles[player.ID]
		if !ok {
			continue
		}

		quotes = append(quotes, ScoreQuote{
			ScoreID:  nil,
			Strategy: strategy,
			PlayerID: player.ID,
			Score:    percentile * coefficient * model.PositionDiscount(player.Position),
		})
	}

	if len(quotes) > 0 {
		if err := s.quoteWriter.RecordScoreQuotes(ctx, quotes); err != nil {
			return fmt.Errorf("refresh league quotes: %w", err)
		}
	}

	s.logger.InfoContext(ctx, "League coefficient quotes refreshed", "league_code", leagueCode, "strategy_id", activation.StrategyID, "players", len(quotes), "coefficient", coefficient)

	return nil
}

func (s *ScoreService) GetLeagueCoefficient(ctx context.Context, leagueCode string) (dto.LeagueCoefficientResponse, bool, error) {
	coefficient, found, err := s.coefficients.Current(ctx, leagueCode)
	if err != nil {
		return dto.LeagueCoefficientResponse{}, false, fmt.Errorf("get league coefficient: %w", err)
	}
	if !found {
		return dto.LeagueCoefficientResponse{}, false, nil
	}
	return dto.LeagueCoefficientDesdeModelo(coefficient), true, nil
}

func (s *ScoreService) RecalculateAfterSync(ctx context.Context, leagueCode string) error {
	s.rankingCache.BeginMutation()
	defer s.rankingCache.EndMutation()

	activation, found, err := s.activations.Active(ctx)
	if err != nil {
		return fmt.Errorf("get active strategy: %w", err)
	}
	if !found {
		return nil
	}

	page, err := s.players.ListPlayers(ctx, model.PlayerFilter{League: leagueCode, Limit: scoreMaxPlayersPerLeague})
	if err != nil {
		return fmt.Errorf("list players for league %s: %w", leagueCode, err)
	}

	return s.recalculate(ctx, activation.StrategyID, page.Items)
}

func (s *ScoreService) GetScore(ctx context.Context, playerID int64) (dto.PlayerScoreResponse, error) {
	player, err := s.players.GetPlayerByID(ctx, playerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return dto.PlayerScoreResponse{}, ErrNotFound
		}
		return dto.PlayerScoreResponse{}, err
	}

	history, err := s.scores.History(ctx, playerID)
	if err != nil {
		return dto.PlayerScoreResponse{}, fmt.Errorf("get player score history: %w", err)
	}
	if len(history) == 0 {
		return dto.PlayerScoreResponse{}, ErrScoreNotFound
	}

	selected := history[0]
	if activation, found, err := s.activations.Active(ctx); err == nil && found {
		for _, h := range history {
			if h.StrategyID == activation.StrategyID {
				selected = h
				break
			}
		}
	}

	coefficient := s.leagueCoefficient(ctx, player.LeagueCode)
	resp := dto.PlayerScoreDesdeModelo(selected, coefficient, s.strategyName(selected.StrategyID))
	resp.Score *= model.PositionDiscount(player.Position)
	return resp, nil
}

func (s *ScoreService) GetScoreHistory(ctx context.Context, playerID int64) ([]dto.PlayerScoreResponse, error) {
	player, err := s.players.GetPlayerByID(ctx, playerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	history, err := s.scores.History(ctx, playerID)
	if err != nil {
		return nil, fmt.Errorf("get player score history: %w", err)
	}

	coefficient := s.leagueCoefficient(ctx, player.LeagueCode)
	discount := model.PositionDiscount(player.Position)
	out := make([]dto.PlayerScoreResponse, len(history))
	for i, score := range history {
		resp := dto.PlayerScoreDesdeModelo(score, coefficient, s.strategyName(score.StrategyID))
		resp.Score *= discount
		out[i] = resp
	}

	return out, nil
}

func (s *ScoreService) leagueCoefficient(ctx context.Context, leagueCode string) float64 {
	coefficient, found, err := s.coefficients.Current(ctx, leagueCode)
	if err != nil {
		s.logger.WarnContext(ctx, "Failed to load league coefficient", "league_code", leagueCode, "error", err.Error())
		return 1.0
	}
	if !found {
		return 1.0
	}
	return coefficient.Coefficient
}

func (s *ScoreService) strategyName(strategyID int) string {
	if strategy, ok := s.strategies[strategyID]; ok {
		return strategy.Name
	}
	return ""
}

func (s *ScoreService) recalculate(ctx context.Context, strategyID int, players []model.Player) error {
	strategy, ok := s.strategies[strategyID]
	if !ok {
		return fmt.Errorf("unknown scoring strategy %d", strategyID)
	}

	type candidate struct {
		player model.Player
		stats  model.PlayerStatistics
		raw    float64
	}

	candidates := make([]candidate, 0, len(players))
	rawsByScope := make(map[model.ScoreScope][]float64)

	for _, p := range players {
		statsList, err := s.statistics.GetPlayerStatistics(ctx, p.ID)
		if err != nil {
			return fmt.Errorf("load statistics for player %d: %w", p.ID, err)
		}
		if len(statsList) == 0 {
			continue
		}

		latest := statsList[0]
		raw := strategy.Score(p.Position, latest)
		candidates = append(candidates, candidate{player: p, stats: latest, raw: raw})

		scope := model.ScoreScope{Position: p.Position, LeagueCode: p.LeagueCode}
		rawsByScope[scope] = append(rawsByScope[scope], raw)
	}

	bucketsByScope := make(map[model.ScoreScope][]int64, len(rawsByScope))
	for scope, raws := range rawsByScope {
		bucketsByScope[scope] = model.BuildHistogram(raws, model.ScoreHistogramBuckets)
	}

	weights := strategy.Weights
	histIDByScope := make(map[model.ScoreScope]int64)
	toSave := make([]model.PlayerScore, 0, len(candidates))
	playerByID := make(map[int64]model.Player, len(candidates))

	for _, c := range candidates {
		playerByID[c.player.ID] = c.player

		exists, err := s.scores.HasScoreFor(ctx, c.player.ID, strategyID, c.stats.ID)
		if err != nil {
			return fmt.Errorf("check existing score for player %d: %w", c.player.ID, err)
		}
		if exists {
			continue
		}

		scope := model.ScoreScope{Position: c.player.Position, LeagueCode: c.player.LeagueCode}
		histogramID, saved := histIDByScope[scope]
		if !saved {
			histogramID, err = s.histograms.Save(ctx, model.ScoreHistogram{
				Position:   scope.Position,
				LeagueCode: scope.LeagueCode,
				Buckets:    bucketsByScope[scope],
			})
			if err != nil {
				return fmt.Errorf("save histogram for %s/%s: %w", scope.Position, scope.LeagueCode, err)
			}
			histIDByScope[scope] = histogramID
		}

		toSave = append(toSave, model.PlayerScore{
			StrategyID:   strategyID,
			Weights:      weights,
			RawScore:     c.raw,
			Percentile:   model.Percentile(bucketsByScope[scope], c.raw),
			PlayerID:     c.player.ID,
			StatisticsID: c.stats.ID,
			HistogramID:  histogramID,
		})
	}

	if err := s.scores.Save(ctx, toSave); err != nil {
		return fmt.Errorf("save player scores: %w", err)
	}

	if err := s.recordQuotes(ctx, strategyID, playerByID, toSave); err != nil {
		return err
	}

	s.logger.InfoContext(ctx, "Player scores recalculated", "strategy_id", strategyID, "computed", len(toSave))

	return nil
}

func (s *ScoreService) recordQuotes(
	ctx context.Context,
	strategyID int,
	players map[int64]model.Player,
	scores []model.PlayerScore,
) error {
	if s.quoteWriter == nil {
		return nil
	}

	strategy := s.strategyName(strategyID)
	coefficients := make(map[string]float64)
	quotes := make([]ScoreQuote, 0, len(scores))
	for i := range scores {
		player, ok := players[scores[i].PlayerID]
		if !ok {
			continue
		}

		coefficient, cached := coefficients[player.LeagueCode]
		if !cached {
			coefficient = s.leagueCoefficient(ctx, player.LeagueCode)
			coefficients[player.LeagueCode] = coefficient
		}

		score := scores[i].Percentile * coefficient * model.PositionDiscount(player.Position)
		quotes = append(quotes, ScoreQuote{
			ScoreID:  &scores[i].ID,
			Strategy: strategy,
			PlayerID: player.ID,
			Score:    score,
		})
	}

	if len(quotes) == 0 {
		return nil
	}

	if err := s.quoteWriter.RecordScoreQuotes(ctx, quotes); err != nil {
		return fmt.Errorf("registrar las cotizaciones: %w", err)
	}

	return nil
}

func (s *ScoreService) ListRanking(ctx context.Context, filter dto.PlayerFilterDTO, sortOrder string, offset int) (dto.PlayerRankingPageResponse, error) {
	s.metrics.RankingQueried()

	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	// Active() se consulta una sola vez por request: el mismo strategyID se
	// usa para construir la clave del cache y para pedir los percentiles, así
	// nunca pueden quedar desincronizados entre sí. El fallback a 0 en error o
	// ausencia preserva el comportamiento que ya tenía rankingItems.
	strategyID := 0
	if activation, found, err := s.activations.Active(ctx); err == nil && found {
		strategyID = activation.StrategyID
	}

	switch sortOrder {
	case "name":
		return s.listRankingByName(ctx, filter, strategyID, offset)
	case "", "score_desc", "score_asc":
		return s.listRankingByScore(ctx, filter, strategyID, offset, sortOrder == "score_asc")
	default:
		return dto.PlayerRankingPageResponse{}, fmt.Errorf("invalid ranking sort %q", sortOrder)
	}
}

func (s *ScoreService) listRankingByName(ctx context.Context, filter dto.PlayerFilterDTO, strategyID, offset int) (dto.PlayerRankingPageResponse, error) {
	key := rankingCacheKey{
		strategyID: strategyID, search: filter.Search, league: filter.League,
		club: filter.Club, position: filter.Position, includeInactive: filter.IncludeInactive,
		sortOrder: "name",
	}

	items, err := s.rankingCache.GetOrCompute(ctx, key, func() ([]dto.PlayerRankingItemResponse, error) {
		modelFilter := dto.PlayerFilterAModelo(filter)
		modelFilter.Page = 1
		modelFilter.Limit = rankingMaxPlayers

		page, err := s.players.ListPlayers(ctx, modelFilter)
		if err != nil {
			return nil, fmt.Errorf("list players for ranking: %w", err)
		}

		built, err := s.rankingItems(ctx, page.Items, strategyID)
		if err != nil {
			return nil, err
		}

		sortRankingByName(built)
		return built, nil
	})
	if err != nil {
		return dto.PlayerRankingPageResponse{}, err
	}

	pageItems, total := rankingPage(items, offset, filter.Limit)
	return dto.PlayerRankingPageResponse{
		Items:  pageItems,
		Offset: offset,
		Limit:  filter.Limit,
		Total:  total,
	}, nil
}

func (s *ScoreService) listRankingByScore(ctx context.Context, filter dto.PlayerFilterDTO, strategyID, offset int, ascending bool) (dto.PlayerRankingPageResponse, error) {
	sortOrder := "score_desc"
	if ascending {
		sortOrder = "score_asc"
	}
	key := rankingCacheKey{
		strategyID: strategyID, search: filter.Search, league: filter.League,
		club: filter.Club, position: filter.Position, includeInactive: filter.IncludeInactive,
		sortOrder: sortOrder,
	}

	items, err := s.rankingCache.GetOrCompute(ctx, key, func() ([]dto.PlayerRankingItemResponse, error) {
		modelFilter := dto.PlayerFilterAModelo(filter)
		modelFilter.Page = 1
		modelFilter.Limit = rankingMaxPlayers

		page, err := s.players.ListPlayers(ctx, modelFilter)
		if err != nil {
			return nil, fmt.Errorf("list players for ranking: %w", err)
		}

		built, err := s.rankingItems(ctx, page.Items, strategyID)
		if err != nil {
			return nil, err
		}

		sortRanking(built, ascending)
		return built, nil
	})
	if err != nil {
		return dto.PlayerRankingPageResponse{}, err
	}

	pageItems, total := rankingPage(items, offset, filter.Limit)
	return dto.PlayerRankingPageResponse{
		Items:  pageItems,
		Offset: offset,
		Limit:  filter.Limit,
		Total:  total,
	}, nil
}

// rankingPage pagina un ranking ya calculado y devuelve copias
// independientes de los items de esa página (ver copyRankingItem): el slice
// que recibe puede ser la entrada guardada en el cache, y el que devuelve
// termina en la respuesta HTTP, en manos de un consumidor que no debería
// poder mutar el estado compartido. La copia es O(limit), nunca O(len(items)).
func rankingPage(items []dto.PlayerRankingItemResponse, offset, limit int) ([]dto.PlayerRankingItemResponse, int) {
	total := len(items)
	start := offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}

	page := make([]dto.PlayerRankingItemResponse, 0, end-start)
	for _, item := range items[start:end] {
		page = append(page, copyRankingItem(item))
	}
	return page, total
}

// copyRankingItem copia un PlayerRankingItemResponse incluyendo los valores
// apuntados por Score y Price. Name/Club/League/Position/ID se copian por
// valor sin riesgo: los strings de Go son inmutables y ID es un int64 plano.
func copyRankingItem(item dto.PlayerRankingItemResponse) dto.PlayerRankingItemResponse {
	copied := item
	if item.Score != nil {
		score := *item.Score
		copied.Score = &score
	}
	if item.Price != nil {
		price := *item.Price
		copied.Price = &price
	}
	return copied
}

func (s *ScoreService) rankingItems(ctx context.Context, players []model.Player, strategyID int) ([]dto.PlayerRankingItemResponse, error) {
	ids := make([]int64, len(players))
	for i, p := range players {
		ids[i] = p.ID
	}

	percentiles, err := s.scores.LatestPercentiles(ctx, ids, strategyID)
	if err != nil {
		return nil, fmt.Errorf("load latest percentiles: %w", err)
	}

	var prices map[int64]model.Credits
	if s.quotes != nil {
		loaded, loadErr := s.quotes.LatestPrices(ctx, ids)
		if loadErr != nil {
			return nil, fmt.Errorf("load latest prices: %w", loadErr)
		}
		prices = loaded
	}

	coefficientCache := make(map[string]float64)
	items := make([]dto.PlayerRankingItemResponse, 0, len(players))
	for _, p := range players {
		item := dto.PlayerRankingItemResponse{
			ID:       p.ID,
			Name:     p.Name,
			Club:     p.ClubName,
			League:   p.LeagueName,
			Position: p.Position,
		}
		if percentile, ok := percentiles[p.ID]; ok {
			coefficient, cached := coefficientCache[p.LeagueCode]
			if !cached {
				coefficient = s.leagueCoefficient(ctx, p.LeagueCode)
				coefficientCache[p.LeagueCode] = coefficient
			}
			score := percentile * coefficient * model.PositionDiscount(p.Position)
			item.Score = &score
		}
		if price, ok := prices[p.ID]; ok {
			rendered := dto.CreditsADecimal(price)
			item.Price = &rendered
		}
		items = append(items, item)
	}

	return items, nil
}

func sortRankingByName(items []dto.PlayerRankingItemResponse) {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Score != nil && items[j].Score == nil
	})
}

func sortRanking(items []dto.PlayerRankingItemResponse, ascending bool) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score == nil && items[j].Score == nil {
			return false
		}
		if items[i].Score == nil {
			return false
		}
		if items[j].Score == nil {
			return true
		}
		if ascending {
			return *items[i].Score < *items[j].Score
		}
		return *items[i].Score > *items[j].Score
	})
}

func (s *ScoreService) GetPriceAt(ctx context.Context, playerID int64, at time.Time) (dto.PlayerPriceResponse, error) {
	player, err := s.players.GetPlayerByID(ctx, playerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return dto.PlayerPriceResponse{}, ErrNotFound
		}
		return dto.PlayerPriceResponse{}, err
	}

	history, err := s.scores.History(ctx, playerID)
	if err != nil {
		return dto.PlayerPriceResponse{}, fmt.Errorf("get player score history: %w", err)
	}

	selected, found := scoreAt(history, at)
	if !found {
		return dto.PlayerPriceResponse{}, ErrScoreNotFound
	}

	coefficient := 1.0
	stored, storedFound, err := s.coefficients.AtOrBefore(ctx, player.LeagueCode, at)
	if err != nil {
		return dto.PlayerPriceResponse{}, fmt.Errorf("get league coefficient at date: %w", err)
	}
	if storedFound {
		coefficient = stored.Coefficient
	}

	score := selected.Percentile * coefficient * model.PositionDiscount(player.Position)
	price := model.DefaultPricePolicy().Price(score)

	return dto.PlayerPriceDesdeModelo(selected, coefficient, score, price, s.strategyName(selected.StrategyID)), nil
}

func (s *ScoreService) GetQuoteHistory(ctx context.Context, playerID int64) ([]dto.PlayerQuoteResponse, error) {
	if _, err := s.players.GetPlayerByID(ctx, playerID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	if s.quotes == nil {
		return []dto.PlayerQuoteResponse{}, nil
	}

	quotes, err := s.quotes.QuoteHistory(ctx, playerID)
	if err != nil {
		return nil, fmt.Errorf("get player quote history: %w", err)
	}

	out := make([]dto.PlayerQuoteResponse, len(quotes))
	for i, quote := range quotes {
		out[i] = dto.PlayerQuoteDesdeModelo(quote)
	}

	return out, nil
}

func scoreAt(history []model.PlayerScore, at time.Time) (model.PlayerScore, bool) {
	for i := range history {
		if !history[i].ComputedAt.After(at) {
			return history[i], true
		}
	}

	return model.PlayerScore{}, false
}
