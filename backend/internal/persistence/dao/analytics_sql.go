package dao

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type AnalyticsDAO interface {
	TradeVolume(ctx context.Context) (model.MarketAnalytics, error)
	OrdersByStatus(ctx context.Context) (map[model.OrderStatus]int64, error)
	OrdersBySide(ctx context.Context) (map[model.OrderSide]int64, error)
	CreditsInCirculation(ctx context.Context) (model.Credits, error)
	ActivePlayers(ctx context.Context) (int64, error)
	ScoreDistribution(ctx context.Context, buckets int) ([]int64, error)
	ActiveStrategy(ctx context.Context) (model.StrategyActivation, bool, error)
	LastSyncRuns(ctx context.Context) ([]model.SyncRunSummary, error)
}

type AnalyticsSql struct {
	db *sql.DB
}

func NewAnalyticsDao(db *sql.DB) *AnalyticsSql {
	return &AnalyticsSql{db: db}
}

// TradeVolume calcula el volumen operado total y de las últimas 24 horas en
// una sola consulta: las dos ventanas escanean la misma tabla, así que separar
// la consulta en dos no ahorra nada y duplica el viaje a la base.
func (d *AnalyticsSql) TradeVolume(ctx context.Context) (model.MarketAnalytics, error) {
	if d.db == nil {
		return model.MarketAnalytics{}, errNilDatabase
	}

	const query = `
		SELECT
			COALESCE(SUM(total_amount), 0),
			COALESCE(SUM(total_amount) FILTER (WHERE executed_at >= NOW() - INTERVAL '24 hours'), 0),
			COUNT(*),
			COUNT(*) FILTER (WHERE executed_at >= NOW() - INTERVAL '24 hours')
		FROM market_trades`

	var (
		totalVolume int64
		volume24h   int64
		totalTrades int64
		trades24h   int64
	)

	if err := d.db.QueryRowContext(ctx, query).Scan(&totalVolume, &volume24h, &totalTrades, &trades24h); err != nil {
		return model.MarketAnalytics{}, fmt.Errorf("calcular el volumen operado: %w", err)
	}

	return model.MarketAnalytics{
		TotalVolume: model.Credits(totalVolume),
		Volume24h:   model.Credits(volume24h),
		TotalTrades: totalTrades,
		Trades24h:   trades24h,
	}, nil
}

func (d *AnalyticsSql) OrdersByStatus(ctx context.Context) (map[model.OrderStatus]int64, error) {
	if d.db == nil {
		return nil, errNilDatabase
	}

	const query = `SELECT status, COUNT(*) FROM market_orders GROUP BY status`

	rows, err := d.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("contar órdenes por estado: %w", err)
	}
	defer func() { _ = rows.Close() }()

	counts := make(map[model.OrderStatus]int64)
	for rows.Next() {
		var (
			status string
			count  int64
		)
		if err := rows.Scan(&status, &count); err != nil {
			return nil, fmt.Errorf("leer el conteo de órdenes por estado: %w", err)
		}
		counts[model.OrderStatus(status)] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer el conteo de órdenes por estado: %w", err)
	}

	return counts, nil
}

func (d *AnalyticsSql) OrdersBySide(ctx context.Context) (map[model.OrderSide]int64, error) {
	if d.db == nil {
		return nil, errNilDatabase
	}

	const query = `SELECT side, COUNT(*) FROM market_orders GROUP BY side`

	rows, err := d.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("contar órdenes por lado: %w", err)
	}
	defer func() { _ = rows.Close() }()

	counts := make(map[model.OrderSide]int64)
	for rows.Next() {
		var (
			side  string
			count int64
		)
		if err := rows.Scan(&side, &count); err != nil {
			return nil, fmt.Errorf("leer el conteo de órdenes por lado: %w", err)
		}
		counts[model.OrderSide(side)] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer el conteo de órdenes por lado: %w", err)
	}

	return counts, nil
}

func (d *AnalyticsSql) CreditsInCirculation(ctx context.Context) (model.Credits, error) {
	if d.db == nil {
		return 0, errNilDatabase
	}

	const query = `SELECT COALESCE(SUM(available_balance + reserved_balance), 0) FROM user_accounts`

	var total int64
	if err := d.db.QueryRowContext(ctx, query).Scan(&total); err != nil {
		return 0, fmt.Errorf("sumar los créditos en circulación: %w", err)
	}

	return model.Credits(total), nil
}

func (d *AnalyticsSql) ActivePlayers(ctx context.Context) (int64, error) {
	if d.db == nil {
		return 0, errNilDatabase
	}

	const query = `SELECT COUNT(*) FROM players WHERE active`

	var count int64
	if err := d.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("contar jugadores activos: %w", err)
	}

	return count, nil
}

// ScoreDistribution agrupa los scores en baldes de percentil con width_bucket,
// que resuelve en una sola pasada por la tabla. width_bucket numera de 1 a
// buckets y reserva 0 y buckets+1 para los valores fuera de rango; como
// percentile vive en [0,1], el único caso borde real es un percentile
// exactamente en 1.0, que cae en buckets+1 y se achata contra el último balde.
func (d *AnalyticsSql) ScoreDistribution(ctx context.Context, buckets int) ([]int64, error) {
	if d.db == nil {
		return nil, errNilDatabase
	}
	if buckets <= 0 {
		return nil, fmt.Errorf("la cantidad de baldes debe ser mayor a cero")
	}

	const query = `
		SELECT width_bucket(percentile::float8, 0, 1, $1) AS bucket, COUNT(*)
		FROM player_scores
		GROUP BY bucket`

	rows, err := d.db.QueryContext(ctx, query, buckets)
	if err != nil {
		return nil, fmt.Errorf("calcular la distribución de scores: %w", err)
	}
	defer func() { _ = rows.Close() }()

	distribution := make([]int64, buckets)
	for rows.Next() {
		var (
			bucket int
			count  int64
		)
		if err := rows.Scan(&bucket, &count); err != nil {
			return nil, fmt.Errorf("leer un balde de la distribución de scores: %w", err)
		}
		distribution[clampBucket(bucket, buckets)] += count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer la distribución de scores: %w", err)
	}

	return distribution, nil
}

func clampBucket(bucket, buckets int) int {
	index := bucket - 1
	if index < 0 {
		return 0
	}
	if index >= buckets {
		return buckets - 1
	}
	return index
}

func (d *AnalyticsSql) ActiveStrategy(ctx context.Context) (model.StrategyActivation, bool, error) {
	if d.db == nil {
		return model.StrategyActivation{}, false, errNilDatabase
	}

	const query = `SELECT id, strategy_id, activated_at, activated_by
		FROM scoring_strategy_activations ORDER BY activated_at DESC, id DESC LIMIT 1`

	var activation model.StrategyActivation
	err := d.db.QueryRowContext(ctx, query).Scan(
		&activation.ID, &activation.StrategyID, &activation.ActivatedAt, &activation.ActivatedBy,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return model.StrategyActivation{}, false, nil
		}
		return model.StrategyActivation{}, false, fmt.Errorf("obtener la estrategia activa: %w", err)
	}

	return activation, true, nil
}

func (d *AnalyticsSql) LastSyncRuns(ctx context.Context) ([]model.SyncRunSummary, error) {
	if d.db == nil {
		return nil, errNilDatabase
	}

	const query = `SELECT type, MAX(started_at) FROM sync_runs GROUP BY type`

	rows, err := d.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("obtener la última corrida por tipo: %w", err)
	}
	defer func() { _ = rows.Close() }()

	summaries := make([]model.SyncRunSummary, 0)
	for rows.Next() {
		var summary model.SyncRunSummary
		var typ string
		if err := rows.Scan(&typ, &summary.LastRunAt); err != nil {
			return nil, fmt.Errorf("leer la última corrida de un tipo: %w", err)
		}
		summary.Type = model.SyncType(typ)
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer la última corrida por tipo: %w", err)
	}

	return summaries, nil
}
