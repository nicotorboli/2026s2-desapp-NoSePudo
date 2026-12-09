package service

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
)

// rankingCacheKey identifica un ranking por todo lo que cambia su contenido:
// la estrategia activa en el momento del cálculo y los filtros/orden que
// recibió el request. offset y limit no entran acá a propósito: el cache
// guarda el universo completo ya ordenado, y la paginación se aplica después
// (ver rankingPage en score.go), así una sola entrada sirve a todas las
// páginas de la misma combinación.
//
// Es un struct comparable, no una clave de string armada con separadores: la
// igualdad de Go compara cada campo por separado, así que un "|" dentro de
// Search nunca puede hacer que dos combinaciones distintas colisionen.
type rankingCacheKey struct {
	search          string
	league          string
	club            string
	position        string
	sortOrder       string
	strategyID      int
	includeInactive bool
}

// rankingInflightKey distingue un cálculo en curso por clave Y por la
// versión vigente cuando se registró. Un request que llega después de una
// invalidación nunca encuentra la llamada vieja acá, porque construye su
// propia clave con la versión actual.
type rankingInflightKey struct {
	key     rankingCacheKey
	version uint64
}

type rankingCacheEntry struct {
	expiresAt time.Time
	value     []dto.PlayerRankingItemResponse
	version   uint64
}

type rankingCacheCall struct {
	err     error
	done    chan struct{}
	value   []dto.PlayerRankingItemResponse
	version uint64
}

// ErrRankingComputePanicked es el sentinel que identifica un pánico
// recuperado durante el cálculo del ranking. Nunca se cachea un resultado
// asociado a este error.
var ErrRankingComputePanicked = errors.New("ranking computation panicked")

// rankingComputePanicError conserva el valor recuperado por recover() y el
// stack trace capturado en ese mismo instante, para diagnóstico en los logs
// del servidor sin obligar a que el mensaje corto del error (Error()) lleve
// un volcado completo del stack.
type rankingComputePanicError struct {
	value any
	stack []byte
}

func (e *rankingComputePanicError) Error() string {
	return fmt.Sprintf("ranking computation panicked: %v", e.value)
}

func (e *rankingComputePanicError) Unwrap() error { return ErrRankingComputePanicked }

// StackTrace expone el stack capturado en el momento del recover. El
// wrapper HTTP lo usa para loguear diagnóstico sin que RankingCache dependa
// de ningún logger.
func (e *rankingComputePanicError) StackTrace() []byte { return e.stack }

func isCallerContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// rankingCacheOnWaiterSubscribed es un gancho exclusivo de test, no-op en
// producción. Es una variable de paquete y no un campo de RankingCache: así
// ninguna instancia real carga este estado, y los tests lo reasignan
// temporalmente (nunca en paralelo entre sí, porque comparten esta única
// variable). Se invoca siempre fuera del mutex, para que un test que llame
// de vuelta al cache desde el gancho no se encuentre con un deadlock.
var rankingCacheOnWaiterSubscribed = func() {}

// runRecoveringPanics ejecuta compute recuperando cualquier pánico y
// convirtiéndolo en un *rankingComputePanicError con el stack capturado en
// el mismo instante del recover. La usan tanto el camino con cache
// (runLeader) como el camino sin cache durante una mutación (ver
// GetOrCompute), para no duplicar el manejo de pánicos entre los dos.
func runRecoveringPanics(compute func() ([]dto.PlayerRankingItemResponse, error)) ([]dto.PlayerRankingItemResponse, error) {
	var value []dto.PlayerRankingItemResponse
	var err error

	func() {
		defer func() {
			if p := recover(); p != nil {
				value = nil
				err = &rankingComputePanicError{value: p, stack: debug.Stack()}
			}
		}()
		value, err = compute()
	}()

	return value, err
}

// RankingCache es un cache en memoria, de un solo proceso, del ranking de
// jugadores ya ordenado. No hay nada compartido entre instancias ni
// infraestructura externa: un mutex, dos mapas acotados y un contador.
type RankingCache struct {
	entries   map[rankingCacheKey]rankingCacheEntry
	inflight  map[rankingInflightKey]*rankingCacheCall
	ttl       time.Duration
	max       int
	version   uint64
	mutations int
	mu        sync.Mutex
}

// NewRankingCache crea un cache con el TTL y el límite de entradas dados.
// ttl <= 0 hace que toda entrada quede vencida apenas se escribe (cachear
// nunca tiene efecto, pero la deduplicación de cálculos concurrentes sigue
// funcionando). maxEntries <= 0 deshabilita el guardado por completo, con la
// misma salvedad: nunca se cachea nada, pero GetOrCompute sigue siendo
// seguro de llamar.
func NewRankingCache(ttl time.Duration, maxEntries int) *RankingCache {
	return &RankingCache{
		ttl:      ttl,
		max:      maxEntries,
		entries:  make(map[rankingCacheKey]rankingCacheEntry),
		inflight: make(map[rankingInflightKey]*rankingCacheCall),
	}
}

// RankingCacheSettings es la configuración inicial del cache de ranking. El
// service no importa configuration a propósito: main traduce Cfg a esto,
// igual que ya hace con SyncSettings.
type RankingCacheSettings struct {
	TTL        time.Duration
	MaxEntries int
}

// DefaultRankingCacheSettings es el punto de partida de un servidor nuevo:
// 30 segundos de TTL, hasta 5 entradas simultáneas.
func DefaultRankingCacheSettings() RankingCacheSettings {
	return RankingCacheSettings{TTL: 30 * time.Second, MaxEntries: 5}
}

// GetOrCompute devuelve el ranking cacheado para key si hay uno vigente;
// si no, lo calcula con compute. Varios requests para la misma clave
// comparten un solo cálculo (deduplicación), salvo que haya una mutación en
// curso (ver BeginMutation/EndMutation), en cuyo caso cada uno calcula por
// su cuenta, con su propio contexto, sin leer ni escribir ningún estado
// compartido del cache.
func (c *RankingCache) GetOrCompute(
	ctx context.Context,
	key rankingCacheKey,
	compute func() ([]dto.PlayerRankingItemResponse, error),
) ([]dto.PlayerRankingItemResponse, error) {
	for {
		c.mu.Lock()
		version := c.version
		mutating := c.mutations > 0

		if mutating {
			c.mu.Unlock()
			return runRecoveringPanics(compute)
		}

		if entry, ok := c.entries[key]; ok {
			if time.Now().Before(entry.expiresAt) && entry.version == version {
				c.mu.Unlock()
				return entry.value, nil
			}
			delete(c.entries, key)
		}

		ik := rankingInflightKey{key: key, version: version}
		if call, ok := c.inflight[ik]; ok {
			c.mu.Unlock()
			rankingCacheOnWaiterSubscribed()
			select {
			case <-call.done:
				c.mu.Lock()
				valid := c.version == call.version
				c.mu.Unlock()
				if valid && !isCallerContextError(call.err) {
					return call.value, call.err
				}
				continue // versión vieja, o la llamada falló por la cancelación de otro caller: reintentar con mi propio ctx
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		call := &rankingCacheCall{done: make(chan struct{}), version: version}
		c.inflight[ik] = call
		c.mu.Unlock()

		return c.runLeader(key, ik, call, compute)
	}
}

func (c *RankingCache) runLeader(
	key rankingCacheKey,
	ik rankingInflightKey,
	call *rankingCacheCall,
	compute func() ([]dto.PlayerRankingItemResponse, error),
) ([]dto.PlayerRankingItemResponse, error) {
	call.value, call.err = runRecoveringPanics(compute)

	c.mu.Lock()
	delete(c.inflight, ik)
	if call.err == nil && c.version == call.version && c.mutations == 0 && c.max > 0 {
		if len(c.entries) >= c.max {
			for k := range c.entries {
				delete(c.entries, k)
				break
			}
		}
		c.entries[key] = rankingCacheEntry{
			value: call.value, expiresAt: time.Now().Add(c.ttl), version: call.version,
		}
	}
	close(call.done)
	c.mu.Unlock()

	return call.value, call.err
}

// BeginMutation marca el comienzo de una escritura que afecta al ranking e
// invalida el cache de inmediato, antes de que esa escritura toque la base.
// Siempre tiene que emparejarse con un EndMutation (típicamente vía defer),
// y tolera mutaciones anidadas o simultáneas: el cache solo vuelve a
// funcionar cuando el contador llega a cero.
func (c *RankingCache) BeginMutation() {
	c.mu.Lock()
	c.mutations++
	c.invalidateLocked()
	c.mu.Unlock()
}

// EndMutation marca el fin de una escritura e invalida de nuevo, para que
// ningún resultado calculado durante la ventana de la mutación sobreviva
// después de que termine.
func (c *RankingCache) EndMutation() {
	c.mu.Lock()
	c.mutations--
	c.invalidateLocked()
	c.mu.Unlock()
}

// invalidateLocked bumpea la versión y vacía las entradas guardadas. Se
// llama siempre con c.mu tomado.
func (c *RankingCache) invalidateLocked() {
	c.version++
	c.entries = make(map[rankingCacheKey]rankingCacheEntry)
}
