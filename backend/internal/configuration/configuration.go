package configuration

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

const (
	minSecretLength = 32
	minBcryptCost   = 4
	maxBcryptCost   = 31

	defaultHost               = "127.0.0.1"
	defaultPort               = "8080"
	defaultAccessTTL          = "15m"
	defaultRefreshTTL         = "168h"
	defaultBcryptCost         = "12"
	defaultInitialUserBalance = "1000"

	defaultLogDir        = "./logs"
	defaultLogKeepMonths = "2"
	minLogKeepMonths     = 1

	defaultSyncRunTimeout = "30m"
	defaultSyncInterval   = "24h"

	minSyncInterval = 15 * time.Minute

	defaultRankingCacheTTL        = "30s"
	defaultRankingCacheMaxEntries = "5"
)

var ErrMissingJWTSecret = errors.New("NSP_JWT_SECRET es obligatorio y debe tener al menos 32 bytes")

type Cfg struct {
	PostgresDataSource     string
	FootballDataAPIKey     string
	Host                   string
	Port                   string
	JWTSecret              string
	SuperuserEmail         string
	SuperuserPassword      string
	LogDir                 string
	AccessTTL              time.Duration
	RefreshTTL             time.Duration
	BcryptCost             int
	LogKeepMonths          int
	InitialUserBalance     int64
	SyncRunTimeout         time.Duration
	SyncPlayersInterval    time.Duration
	SyncStatisticsInterval time.Duration
	SyncPlayersEnabled     bool
	SyncStatisticsEnabled  bool
	RankingCacheTTL        time.Duration
	RankingCacheMaxEntries int
}

func LoadCfg() (*Cfg, error) {
	jwtSecret := os.Getenv("NSP_JWT_SECRET")
	if len(jwtSecret) < minSecretLength {
		return nil, ErrMissingJWTSecret
	}

	accessTTL, err := durationFromEnv("NSP_ACCESS_TTL", defaultAccessTTL)
	if err != nil {
		return nil, err
	}

	refreshTTL, err := durationFromEnv("NSP_REFRESH_TTL", defaultRefreshTTL)
	if err != nil {
		return nil, err
	}

	bcryptCost, err := bcryptCostFromEnv()
	if err != nil {
		return nil, err
	}

	syncRunTimeout, err := durationFromEnv("NSP_SYNC_RUN_TIMEOUT", defaultSyncRunTimeout)
	if err != nil {
		return nil, err
	}

	syncPlayersInterval, err := syncIntervalFromEnv("NSP_SYNC_PLAYERS_INTERVAL")
	if err != nil {
		return nil, err
	}

	syncStatisticsInterval, err := syncIntervalFromEnv("NSP_SYNC_STATISTICS_INTERVAL")
	if err != nil {
		return nil, err
	}

	initialUserBalance, err := initialUserBalanceFromEnv()
	if err != nil {
		return nil, err
	}

	logKeepMonths, err := logKeepMonthsFromEnv()
	if err != nil {
		return nil, err
	}

	rankingCacheTTL, err := rankingCacheTTLFromEnv()
	if err != nil {
		return nil, err
	}

	rankingCacheMaxEntries, err := rankingCacheMaxEntriesFromEnv()
	if err != nil {
		return nil, err
	}

	return &Cfg{
		PostgresDataSource:     os.Getenv("NSPPSQLDS"),
		FootballDataAPIKey:     os.Getenv("NSPFOOTBALLDATAAPIKEY"),
		Host:                   cmp.Or(os.Getenv("NSPHOST"), defaultHost),
		Port:                   cmp.Or(os.Getenv("NSPPORT"), defaultPort),
		JWTSecret:              jwtSecret,
		SuperuserEmail:         os.Getenv("NSP_SUPERUSER_EMAIL"),
		SuperuserPassword:      os.Getenv("NSP_SUPERUSER_PASSWORD"),
		LogDir:                 cmp.Or(os.Getenv("NSP_LOG_DIR"), defaultLogDir),
		AccessTTL:              accessTTL,
		RefreshTTL:             refreshTTL,
		BcryptCost:             bcryptCost,
		LogKeepMonths:          logKeepMonths,
		InitialUserBalance:     initialUserBalance,
		SyncRunTimeout:         syncRunTimeout,
		SyncPlayersInterval:    syncPlayersInterval,
		SyncStatisticsInterval: syncStatisticsInterval,
		SyncPlayersEnabled:     syncEnabledFromEnv("NSP_SYNC_PLAYERS_ENABLED"),
		SyncStatisticsEnabled:  syncEnabledFromEnv("NSP_SYNC_STATISTICS_ENABLED"),
		RankingCacheTTL:        rankingCacheTTL,
		RankingCacheMaxEntries: rankingCacheMaxEntries,
	}, nil
}

func (c *Cfg) GetServerAddress() string {
	return fmt.Sprintf("%s:%s", c.Host, c.Port)
}

func (c *Cfg) HasSuperuserCredentials() bool {
	return c.SuperuserEmail != "" && c.SuperuserPassword != ""
}

func durationFromEnv(name, fallback string) (time.Duration, error) {
	raw := cmp.Or(os.Getenv(name), fallback)

	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %q no es una duración válida: %w", name, raw, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s: %q debe ser una duración positiva", name, raw)
	}

	return value, nil
}

func initialUserBalanceFromEnv() (int64, error) {
	const name = "NSP_INITIAL_USER_BALANCE"
	raw := cmp.Or(os.Getenv(name), defaultInitialUserBalance)

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %q no es un entero: %w", name, raw, err)
	}
	if value < 0 {
		return 0, fmt.Errorf("%s: %d no puede ser negativo", name, value)
	}

	return value, nil
}

func bcryptCostFromEnv() (int, error) {
	const name = "NSP_BCRYPT_COST"
	raw := cmp.Or(os.Getenv(name), defaultBcryptCost)

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %q no es un entero: %w", name, raw, err)
	}
	if value < minBcryptCost || value > maxBcryptCost {
		return 0, fmt.Errorf("%s: %d está fuera del rango [%d, %d]", name, value, minBcryptCost, maxBcryptCost)
	}

	return value, nil
}

func logKeepMonthsFromEnv() (int, error) {
	const name = "NSP_LOG_KEEP_MONTHS"
	raw := cmp.Or(os.Getenv(name), defaultLogKeepMonths)

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %q no es un entero: %w", name, raw, err)
	}
	if value < minLogKeepMonths {
		return 0, fmt.Errorf("%s: %d debe ser al menos %d", name, value, minLogKeepMonths)
	}

	return value, nil
}

// syncIntervalFromEnv lee un intervalo de sincronización y exige el mínimo.
func syncIntervalFromEnv(name string) (time.Duration, error) {
	value, err := durationFromEnv(name, defaultSyncInterval)
	if err != nil {
		return 0, err
	}
	if value < minSyncInterval {
		return 0, fmt.Errorf("%s: %q debe ser de al menos %s", name, value, minSyncInterval)
	}
	return value, nil
}

// syncEnabledFromEnv lee un flag de sincronización con default habilitado: solo
// el valor explícito "false" lo apaga.
func syncEnabledFromEnv(name string) bool {
	return os.Getenv(name) != "false"
}

// rankingCacheTTLFromEnv lee el TTL del cache de ranking. A diferencia de
// durationFromEnv, acepta valores no positivos a propósito: ttl <= 0 es un
// comportamiento definido de RankingCache (cachear nunca tiene efecto, pero
// la deduplicación de cálculos concurrentes sigue funcionando), no una
// configuración inválida que haya que rechazar.
func rankingCacheTTLFromEnv() (time.Duration, error) {
	const name = "NSP_RANKING_CACHE_TTL"
	raw := cmp.Or(os.Getenv(name), defaultRankingCacheTTL)

	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %q no es una duración válida: %w", name, raw, err)
	}

	return value, nil
}

// rankingCacheMaxEntriesFromEnv lee el límite de entradas del cache de
// ranking. Igual que el TTL, acepta valores no positivos: maxEntries <= 0
// deshabilita el guardado sin afectar la deduplicación.
func rankingCacheMaxEntriesFromEnv() (int, error) {
	const name = "NSP_RANKING_CACHE_MAX_ENTRIES"
	raw := cmp.Or(os.Getenv(name), defaultRankingCacheMaxEntries)

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %q no es un entero: %w", name, raw, err)
	}

	return value, nil
}
