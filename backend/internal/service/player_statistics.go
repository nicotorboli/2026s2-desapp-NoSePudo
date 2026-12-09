package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/adapters/whoscored"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
)

var (
	ErrStatisticsRateLimitExceeded = errors.New("statistics provider rate limit exceeded")
	ErrStatisticsProviderBlocked   = errors.New("statistics provider blocked the request")
)

const maxPlayersPerLeague = 10000

type PlayerStatisticsRepository interface {
	SaveStatistics(ctx context.Context, rows []model.PlayerStatistics) (int, int, error)
	GetPlayerStatistics(ctx context.Context, playerID int64) ([]model.PlayerStatistics, error)
}

type WhoscoredClient interface {
	FetchLeagueStatistics(ctx context.Context, leagueCode string) ([]whoscored.PlayerStatisticsRow, error)
}

type PlayerStatisticsOption func(*PlayerStatisticsServiceImpl)

// WithPlayerStatisticsRankingCache cablea la instancia compartida de
// RankingCache. Pasar nil deja el cache deshabilitado por defecto, igual que
// ScoreService y SyncRunService.
func WithPlayerStatisticsRankingCache(cache *RankingCache) PlayerStatisticsOption {
	return func(s *PlayerStatisticsServiceImpl) {
		if cache == nil {
			return
		}
		s.rankingCache = cache
	}
}

type PlayerStatisticsServiceImpl struct {
	adapter      WhoscoredClient
	players      PlayerRepository
	statistics   PlayerStatisticsRepository
	scores       *ScoreService
	logger       *slog.Logger
	rankingCache *RankingCache
}

func NewPlayerStatisticsService(
	adapter WhoscoredClient,
	players PlayerRepository,
	statistics PlayerStatisticsRepository,
	scores *ScoreService,
	logger *slog.Logger,
	options ...PlayerStatisticsOption,
) *PlayerStatisticsServiceImpl {
	service := &PlayerStatisticsServiceImpl{
		adapter:      adapter,
		players:      players,
		statistics:   statistics,
		scores:       scores,
		logger:       logger,
		rankingCache: NewRankingCache(0, 0),
	}

	for _, option := range options {
		option(service)
	}

	return service
}

func (s *PlayerStatisticsServiceImpl) GetPlayerStatistics(ctx context.Context, playerID int64) ([]dto.PlayerStatisticsResponse, error) {
	if _, err := s.players.GetPlayerByID(ctx, playerID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	rows, err := s.statistics.GetPlayerStatistics(ctx, playerID)
	if err != nil {
		return nil, fmt.Errorf("service get player statistics: %w", err)
	}

	items := make([]dto.PlayerStatisticsResponse, len(rows))
	for i, row := range rows {
		items[i] = dto.PlayerStatisticsDesdeModelo(row)
	}

	return items, nil
}

// SyncStatistics sincroniza todas las ligas y, por cada una, recalcula los
// scores (ver RecalculateAfterSync). BeginMutation/EndMutation acá afuera
// envuelve el loop completo: cada liga ya abre y cierra su propio bracket
// interno dentro de RecalculateAfterSync, pero sin este bracket exterior el
// contador de mutaciones volvería a cero entre una liga y la siguiente, y el
// cache podría guardar un ranking con una liga ya recalculada y las demás
// todavía no.
func (s *PlayerStatisticsServiceImpl) SyncStatistics(ctx context.Context) (dto.SyncStatisticsResponse, error) {
	s.rankingCache.BeginMutation()
	defer s.rankingCache.EndMutation()

	totalProcessed := 0
	totalMatched := 0
	totalUnmatched := 0
	totalInserted := 0

	for i, code := range defaultLeagues {
		select {
		case <-ctx.Done():
			return dto.SyncStatisticsResponse{}, ctx.Err()
		default:
		}

		reportProgress(ctx, i+1, len(defaultLeagues), fmt.Sprintf("Synchronizing league %s", code))
		s.logger.InfoContext(ctx, "Starting statistics sync for league", "league_code", code)

		proc, matched, unmatched, inserted, err := s.syncLeague(ctx, code)
		if err != nil {
			if errors.Is(err, ErrStatisticsRateLimitExceeded) || errors.Is(err, ErrStatisticsProviderBlocked) {
				if totalProcessed > 0 {
					return dto.SyncStatisticsResponse{
						Status:         "partial_success",
						Message:        fmt.Sprintf("Statistics sync partially completed; provider failed on league %s", code),
						TotalProcessed: totalProcessed,
						TotalMatched:   totalMatched,
						TotalUnmatched: totalUnmatched,
						TotalInserted:  totalInserted,
					}, nil
				}
				return dto.SyncStatisticsResponse{}, err
			}
			s.logger.ErrorContext(ctx, "Failed to sync statistics for league", "league_code", code, "error", err.Error())
			return dto.SyncStatisticsResponse{}, fmt.Errorf("sync statistics league %s: %w", code, err)
		}

		totalProcessed += proc
		totalMatched += matched
		totalUnmatched += unmatched
		totalInserted += inserted
		s.logger.InfoContext(ctx, "Completed statistics sync for league", "league_code", code, "processed", proc, "matched", matched, "unmatched", unmatched, "inserted", inserted)

		if err := s.scores.RecalculateAfterSync(ctx, code); err != nil {
			s.logger.ErrorContext(ctx, "Failed to recalculate scores after statistics sync", "league_code", code, "error", err.Error())
			return dto.SyncStatisticsResponse{}, fmt.Errorf("recalculate scores for league %s: %w", code, err)
		}
	}

	return dto.SyncStatisticsResponse{
		Status:         "success",
		Message:        "Player statistics synchronization completed successfully",
		TotalProcessed: totalProcessed,
		TotalMatched:   totalMatched,
		TotalUnmatched: totalUnmatched,
		TotalInserted:  totalInserted,
	}, nil
}

func (s *PlayerStatisticsServiceImpl) syncLeague(ctx context.Context, code string) (int, int, int, int, error) {
	rows, err := s.adapter.FetchLeagueStatistics(ctx, code)
	if err != nil {
		return 0, 0, 0, 0, mapAdapterError(err, code)
	}

	page, err := s.players.ListPlayers(ctx, model.PlayerFilter{League: code, Limit: maxPlayersPerLeague})
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("list players for league %s: %w", code, err)
	}

	clubIndex, nameIndex := buildMatchIndexes(page.Items)

	matched := make([]model.PlayerStatistics, 0, len(rows))
	unmatched := 0
	for _, row := range rows {
		playerID, ok := clubIndex[model.NormalizeName(row.Name)+"|"+model.NormalizeClub(row.ClubName)]
		if !ok {
			playerID, ok = nameIndex[model.NormalizeName(row.Name)]
		}
		if !ok {
			unmatched++
			continue
		}
		matched = append(matched, model.PlayerStatistics{
			PlayerID:      playerID,
			Goals:         row.Goals,
			Assists:       row.Assists,
			Shots:         row.Shots,
			KeyPasses:     row.KeyPasses,
			Dribbles:      row.Dribbles,
			Tackles:       row.Tackles,
			Interceptions: row.Interceptions,
			Fouls:         row.Fouls,
			Clears:        row.Clears,
			Blocks:        row.Blocks,
			WasDribbled:   row.WasDribbled,
			Rating:        row.Rating,
		})
	}

	inserted := 0
	if len(matched) > 0 {
		_, inserted, err = s.statistics.SaveStatistics(ctx, matched)
		if err != nil {
			return 0, 0, 0, 0, fmt.Errorf("save statistics for league %s: %w", code, err)
		}
	}

	return len(rows), len(matched), unmatched, inserted, nil
}

// buildMatchIndexes arma los dos índices de matcheo de una liga: el de
// nombre+club normalizado y el de nombre único, usado como fallback cuando
// los proveedores nombran distinto al club. Los nombres duplicados quedan
// fuera del índice de nombres para no producir matcheos falsos.
func buildMatchIndexes(players []model.Player) (map[string]int64, map[string]int64) {
	clubIndex := make(map[string]int64, len(players))
	nameCount := make(map[string]int, len(players))
	nameIndex := make(map[string]int64, len(players))

	for _, p := range players {
		nameKey := model.NormalizeName(p.Name)
		nameCount[nameKey]++

		clubKey := nameKey + "|" + model.NormalizeClub(p.ClubName)
		if _, exists := clubIndex[clubKey]; !exists {
			clubIndex[clubKey] = p.ID
		}
		if _, exists := nameIndex[nameKey]; !exists {
			nameIndex[nameKey] = p.ID
		}
	}

	for name, count := range nameCount {
		if count > 1 {
			delete(nameIndex, name)
		}
	}

	return clubIndex, nameIndex
}

func mapAdapterError(err error, code string) error {
	if errors.Is(err, whoscored.ErrRateLimitExceeded) {
		return ErrStatisticsRateLimitExceeded
	}
	if errors.Is(err, whoscored.ErrBotChallenge) {
		return ErrStatisticsProviderBlocked
	}

	return fmt.Errorf("fetch statistics for league %s: %w", code, err)
}
