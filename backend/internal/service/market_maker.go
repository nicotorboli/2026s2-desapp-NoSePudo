package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
)

const (
	TokensPerPlayer   = 100
	initialQuoteUnits = 1
	initialStrategy   = "initial"
	initialVersion    = "1"
	marketMakerActor  = "market-maker"
	scoreQuoteVersion = "1"
)

const quoteRefreshBatchSize = 500

type ScoreQuote struct {
	ScoreID  *int64
	Strategy string
	PlayerID int64
	Score    float64
}

type MarketMakerService struct {
	market *repository.MarketRepository
	now    func() time.Time
}

func NewMarketMakerService(market *repository.MarketRepository, now func() time.Time) *MarketMakerService {
	return &MarketMakerService{market: market, now: now}
}

func (s *MarketMakerService) Bootstrap(ctx context.Context) error {
	superuser, err := s.market.MarketMaker(ctx)
	if err != nil {
		return fmt.Errorf("el creador de mercado necesita un superusuario: %w", err)
	}

	playerIDs, err := s.market.ActivePlayerIDs(ctx)
	if err != nil {
		return fmt.Errorf("listar los jugadores activos: %w", err)
	}

	for _, playerID := range playerIDs {
		if bootstrapErr := s.bootstrapPlayer(ctx, superuser.ID, playerID); bootstrapErr != nil {
			return fmt.Errorf("preparar el mercado del jugador %d: %w", playerID, bootstrapErr)
		}
	}

	return nil
}

func (s *MarketMakerService) bootstrapPlayer(ctx context.Context, superuserID, playerID int64) error {
	return s.market.WithPlayerLocked(ctx, playerID, func(ctx context.Context, session *repository.MarketSession) error {
		if _, err := session.InsertInitialQuote(ctx, playerID, model.CreditsFromUnits(initialQuoteUnits)); err != nil {
			return err
		}

		if _, err := session.CreatePositionIfAbsent(ctx, model.Position{
			UserID:            superuserID,
			PlayerID:          playerID,
			AvailableQuantity: TokensPerPlayer,
		}); err != nil {
			return err
		}

		return s.restUnsoldInventory(ctx, session, superuserID, playerID)
	})
}

func (s *MarketMakerService) restUnsoldInventory(
	ctx context.Context,
	session *repository.MarketSession,
	superuserID, playerID int64,
) error {
	if _, err := session.LiveMarketMakerOrder(ctx, playerID, model.SideSell); err == nil {
		return nil
	} else if !errors.Is(err, model.ErrOrderNotFound) {
		return err
	}

	position, err := session.LockPosition(ctx, superuserID, playerID)
	if err != nil {
		return err
	}
	if position.AvailableQuantity == 0 {
		return nil
	}

	quote, err := session.LatestQuote(ctx, playerID)
	if err != nil {
		return err
	}

	return s.restAtQuote(ctx, session, &position, quote.Price, position.AvailableQuantity)
}

func (s *MarketMakerService) restAtQuote(
	ctx context.Context,
	session *repository.MarketSession,
	position *model.Position,
	price model.Credits,
	quantity int64,
) error {
	before := *position
	if err := position.ReserveTokens(quantity); err != nil {
		return err
	}

	change := repository.PositionChange{Before: before, After: *position}
	if err := session.SavePosition(ctx, marketMakerActor, repository.ActionReserve, change); err != nil {
		return err
	}

	_, err := session.InsertOrder(ctx, marketMakerActor, model.Order{
		CreatedAt:   s.now(),
		UpdatedAt:   s.now(),
		Side:        model.SideSell,
		TimeInForce: model.GoodTillCancelled,
		Status:      model.StatusPending,
		UserID:      position.UserID,
		PlayerID:    position.PlayerID,
		Quantity:    quantity,
		Price:       price,
		MarketMaker: true,
	})

	return err
}

func (s *MarketMakerService) RecordQuote(ctx context.Context, playerID int64, price model.Credits, strategy, version string) error {
	return s.recordQuote(ctx, model.PlayerQuote{
		CreatedAt:       s.now(),
		Strategy:        strategy,
		StrategyVersion: version,
		PlayerID:        playerID,
		Price:           price,
	})
}

func (s *MarketMakerService) RecordScoreQuote(ctx context.Context, playerID int64, score float64, scoreID *int64, strategyName string) error {
	return s.RecordScoreQuotes(ctx, []ScoreQuote{{ScoreID: scoreID, Strategy: strategyName, PlayerID: playerID, Score: score}})
}

func (s *MarketMakerService) RecordScoreQuotes(ctx context.Context, quotes []ScoreQuote) error {
	if len(quotes) == 0 {
		return nil
	}

	superuser, err := s.market.MarketMaker(ctx)
	if err != nil {
		return fmt.Errorf("el creador de mercado necesita un superusuario: %w", err)
	}

	for start := 0; start < len(quotes); start += quoteRefreshBatchSize {
		end := start + quoteRefreshBatchSize
		if end > len(quotes) {
			end = len(quotes)
		}

		chunk := make([]ScoreQuote, end-start)
		copy(chunk, quotes[start:end])
		sort.Slice(chunk, func(i, j int) bool { return chunk[i].PlayerID < chunk[j].PlayerID })

		if err := s.recordScoreQuotesChunk(ctx, superuser.ID, chunk); err != nil {
			return fmt.Errorf("registrar las cotizaciones: %w", err)
		}
	}

	return nil
}

func (s *MarketMakerService) recordScoreQuotesChunk(ctx context.Context, superuserID int64, chunk []ScoreQuote) error {
	policy := model.DefaultPricePolicy()
	ids := make([]int64, len(chunk))
	batch := make([]model.PlayerQuote, len(chunk))
	for i, quote := range chunk {
		ids[i] = quote.PlayerID
		batch[i] = model.PlayerQuote{
			CreatedAt:       s.now(),
			ScoreID:         quote.ScoreID,
			Strategy:        quote.Strategy,
			StrategyVersion: scoreQuoteVersion,
			PlayerID:        quote.PlayerID,
			Price:           policy.Price(quote.Score),
		}
	}

	return s.market.WithPlayersLocked(ctx, ids, func(ctx context.Context, session *repository.MarketSession) error {
		if err := session.RecordQuotes(ctx, batch); err != nil {
			return err
		}

		positions, err := session.LockPositions(ctx, superuserID, ids)
		if err != nil {
			return err
		}

		orders, err := session.LiveMarketMakerOrders(ctx, ids, model.SideSell)
		if err != nil {
			return err
		}

		repreciados := make(map[int64]struct{}, len(batch))
		for _, quote := range batch {
			if _, repeated := repreciados[quote.PlayerID]; repeated {
				continue
			}
			repreciados[quote.PlayerID] = struct{}{}

			if err := s.repriceLocked(ctx, session, quote.PlayerID, quote.Price, positions, orders); err != nil {
				return fmt.Errorf("repreciar al jugador %d: %w", quote.PlayerID, err)
			}
		}

		return nil
	})
}

func (s *MarketMakerService) recordQuote(ctx context.Context, quote model.PlayerQuote) error {
	superuser, err := s.market.MarketMaker(ctx)
	if err != nil {
		return fmt.Errorf("el creador de mercado necesita un superusuario: %w", err)
	}

	return s.market.WithPlayerLocked(ctx, quote.PlayerID, func(ctx context.Context, session *repository.MarketSession) error {
		if _, recordErr := session.RecordQuote(ctx, quote); recordErr != nil {
			return recordErr
		}

		return s.repriceInventory(ctx, session, superuser.ID, quote.PlayerID, quote.Price)
	})
}

func (s *MarketMakerService) repriceInventory(
	ctx context.Context,
	session *repository.MarketSession,
	superuserID, playerID int64,
	price model.Credits,
) error {
	positions, err := session.LockPositions(ctx, superuserID, []int64{playerID})
	if err != nil {
		return err
	}

	orders, err := session.LiveMarketMakerOrders(ctx, []int64{playerID}, model.SideSell)
	if err != nil {
		return err
	}

	return s.repriceLocked(ctx, session, playerID, price, positions, orders)
}

func (s *MarketMakerService) repriceLocked(
	ctx context.Context,
	session *repository.MarketSession,
	playerID int64,
	price model.Credits,
	positions map[int64]model.Position,
	orders map[int64]model.Order,
) error {
	position, found := positions[playerID]
	if !found {
		return nil
	}

	resting, found := orders[playerID]
	if !found {
		return s.restWhatIsAvailable(ctx, session, &position, price)
	}

	if err := s.cancelRestingInventory(ctx, session, &position, resting); err != nil {
		return err
	}

	return s.restWhatIsAvailable(ctx, session, &position, price)
}

func (s *MarketMakerService) cancelRestingInventory(
	ctx context.Context,
	session *repository.MarketSession,
	position *model.Position,
	resting model.Order,
) error {
	remaining := resting.RemainingQuantity()

	before := *position
	if err := position.ReleaseReservedTokens(remaining); err != nil {
		return err
	}

	change := repository.PositionChange{Before: before, After: *position}
	if err := session.SavePosition(ctx, marketMakerActor, repository.ActionRelease, change); err != nil {
		return err
	}

	orderBefore := resting
	if err := resting.Cancel(s.now()); err != nil {
		return err
	}

	orderChange := repository.OrderChange{Before: orderBefore, After: resting}

	return session.SaveOrder(ctx, marketMakerActor, repository.ActionCancel, orderChange)
}

func (s *MarketMakerService) restWhatIsAvailable(
	ctx context.Context,
	session *repository.MarketSession,
	position *model.Position,
	price model.Credits,
) error {
	if position.AvailableQuantity == 0 {
		return nil
	}

	return s.restAtQuote(ctx, session, position, price, position.AvailableQuantity)
}
