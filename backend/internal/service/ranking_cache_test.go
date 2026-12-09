package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
)

// fakeDeadlineContext es un context.Context de prueba que permite forzar
// deliberadamente un DeadlineExceeded, sin depender de ningún timer real.
type fakeDeadlineContext struct {
	done chan struct{}
	err  atomic.Value
}

func newFakeDeadlineContext() *fakeDeadlineContext {
	return &fakeDeadlineContext{done: make(chan struct{})}
}

func (c *fakeDeadlineContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *fakeDeadlineContext) Done() <-chan struct{}       { return c.done }
func (c *fakeDeadlineContext) Value(key any) any           { return nil }

func (c *fakeDeadlineContext) Err() error {
	if v := c.err.Load(); v != nil {
		return v.(error)
	}
	return nil
}

func (c *fakeDeadlineContext) fireDeadlineExceeded() {
	c.err.Store(context.DeadlineExceeded)
	close(c.done)
}

func withWaiterSubscribedHook(t *testing.T, onSubscribed func()) {
	t.Helper()
	prev := rankingCacheOnWaiterSubscribed
	rankingCacheOnWaiterSubscribed = onSubscribed
	t.Cleanup(func() { rankingCacheOnWaiterSubscribed = prev })
}

func rankingValue(ids ...int64) []dto.PlayerRankingItemResponse {
	items := make([]dto.PlayerRankingItemResponse, len(ids))
	for i, id := range ids {
		items[i] = dto.PlayerRankingItemResponse{ID: id}
	}
	return items
}

// --- Comportamiento normal: hit, miss, TTL, límite de entradas ---

func TestRankingCacheGetOrCompute_MissComputesOnce(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	calls := 0
	value, err := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	})
	if err != nil {
		t.Fatalf("no se esperaba error, got %v", err)
	}
	if !reflect.DeepEqual(value, rankingValue(1)) {
		t.Fatalf("valor inesperado: %v", value)
	}
	if calls != 1 {
		t.Fatalf("se esperaba 1 llamada a compute, got %d", calls)
	}
}

func TestRankingCacheGetOrCompute_HitDoesNotCallComputeAgain(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	calls := 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}

	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}

	if calls != 1 {
		t.Fatalf("la segunda llamada debería ser un hit, got %d llamadas a compute", calls)
	}
}

func TestRankingCacheGetOrCompute_TTLExpiryForcesRecompute(t *testing.T) {
	cache := NewRankingCache(10*time.Millisecond, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	calls := 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}

	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}

	if calls != 2 {
		t.Fatalf("tras vencer el TTL se esperaba recalcular, got %d llamadas", calls)
	}
}

func TestRankingCacheGetOrCompute_MaxEntriesBoundsSize(t *testing.T) {
	cache := NewRankingCache(time.Minute, 2)

	for i := 0; i < 5; i++ {
		key := rankingCacheKey{sortOrder: fmt.Sprintf("order-%d", i)}
		if _, err := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			return rankingValue(1), nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	if len(cache.entries) > 2 {
		t.Fatalf("maxEntries=2: no debería haber más de 2 entradas, got %d", len(cache.entries))
	}
}

func TestRankingCacheGetOrCompute_MaxEntriesZeroNeverCachesButStillDedupes(t *testing.T) {
	cache := NewRankingCache(time.Minute, 0)
	key := rankingCacheKey{sortOrder: "score_desc"}

	calls := 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}

	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}

	if calls != 2 {
		t.Fatalf("con maxEntries<=0 nunca debería haber un hit, got %d llamadas", calls)
	}
	if len(cache.entries) != 0 {
		t.Fatal("con maxEntries<=0 no debería quedar nada guardado")
	}
}

func TestRankingCacheGetOrCompute_TTLZeroEntryExpiresImmediately(t *testing.T) {
	cache := NewRankingCache(0, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	calls := 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}

	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.GetOrCompute(context.Background(), key, compute); err != nil {
		t.Fatal(err)
	}

	if calls != 2 {
		t.Fatalf("con ttl<=0 cada lectura debería encontrar la entrada ya vencida, got %d llamadas", calls)
	}
}

// --- Deduplicación concurrente ---

func TestRankingCacheGetOrCompute_ConcurrentSameKeyDedupes(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})

	const waiters = 5
	results := make(chan []dto.PlayerRankingItemResponse, waiters+1)

	go func() {
		got, _ := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			calls.Add(1)
			close(started)
			<-release
			return rankingValue(1), nil
		})
		results <- got
	}()
	<-started

	for i := 0; i < waiters; i++ {
		go func() {
			got, _ := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
				calls.Add(1)
				return rankingValue(99), nil // nunca debería ejecutarse
			})
			results <- got
		}()
	}

	close(release)

	for i := 0; i < waiters+1; i++ {
		got := <-results
		if !reflect.DeepEqual(got, rankingValue(1)) {
			t.Fatalf("todos deberían compartir el resultado del líder, got %v", got)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("compute debería haberse ejecutado una sola vez, got %d", calls.Load())
	}
}

// --- Pánicos ---

func TestRankingCacheGetOrCompute_PanicNeverCachesAndUnblocksEveryone(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	started := make(chan struct{})
	release := make(chan struct{})
	waiterSubscribed := make(chan struct{})
	withWaiterSubscribedHook(t, func() { close(waiterSubscribed) })

	leaderErrCh := make(chan error, 1)
	go func() {
		_, err := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(started)
			<-release
			panic("boom")
		})
		leaderErrCh <- err
	}()
	<-started

	waiterErrCh := make(chan error, 1)
	go func() {
		_, err := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			t.Error("el waiter no debería ejecutar compute, debería engancharse al líder")
			return nil, nil
		})
		waiterErrCh <- err
	}()
	<-waiterSubscribed // determinístico: el waiter ya está parado en el select

	close(release)

	leaderErr := <-leaderErrCh
	waiterErr := <-waiterErrCh

	if !errors.Is(leaderErr, ErrRankingComputePanicked) {
		t.Fatalf("líder: esperaba ErrRankingComputePanicked, got %v", leaderErr)
	}
	if !errors.Is(waiterErr, ErrRankingComputePanicked) {
		t.Fatalf("waiter: esperaba ErrRankingComputePanicked, got %v", waiterErr)
	}

	var panicErr *rankingComputePanicError
	if !errors.As(leaderErr, &panicErr) {
		t.Fatalf("esperaba un *rankingComputePanicError, got %T", leaderErr)
	}
	if len(panicErr.StackTrace()) == 0 {
		t.Fatal("el stack trace capturado está vacío")
	}

	if len(cache.entries) != 0 || len(cache.inflight) != 0 {
		t.Fatal("no debería haber quedado nada cacheado ni inflight tras un pánico")
	}
}

// --- Invalidación durante un cálculo, versionado e inflight ---

func TestRankingCacheGetOrCompute_NewRequestAfterInvalidateDoesNotJoinStaleLeader(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	v1Release := make(chan struct{})
	v1Started := make(chan struct{})
	go func() {
		_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(v1Started)
			<-v1Release
			return rankingValue(1), nil
		})
	}()
	<-v1Started

	cache.forceInvalidateForTest()

	v2Value := rankingValue(2)
	done := make(chan []dto.PlayerRankingItemResponse, 1)
	go func() {
		got, _ := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			return v2Value, nil
		})
		done <- got
	}()

	select {
	case got := <-done:
		if !reflect.DeepEqual(got, v2Value) {
			t.Fatalf("esperaba el valor calculado bajo la versión nueva, got %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("el request posterior a la invalidación se enganchó al cálculo viejo (V1) en vez de calcular bajo V2")
	}

	close(v1Release)
}

func TestRankingCacheGetOrCompute_WaiterRevalidatesVersionBeforeTrustingStaleResult(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	v1Started := make(chan struct{})
	v1Release := make(chan struct{})
	v1Value := rankingValue(1)

	go func() {
		_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(v1Started)
			<-v1Release
			return v1Value, nil
		})
	}()
	<-v1Started

	waiterSubscribed := make(chan struct{})
	withWaiterSubscribedHook(t, func() { close(waiterSubscribed) })

	waiterValue := rankingValue(2)
	waiterDone := make(chan []dto.PlayerRankingItemResponse, 1)
	go func() {
		got, _ := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			return waiterValue, nil
		})
		waiterDone <- got
	}()
	<-waiterSubscribed

	cache.forceInvalidateForTest()
	close(v1Release)

	got := <-waiterDone
	if reflect.DeepEqual(got, v1Value) {
		t.Fatal("el waiter aceptó el resultado calculado antes de la invalidación")
	}
	if !reflect.DeepEqual(got, waiterValue) {
		t.Fatalf("el waiter debería haber recalculado bajo la versión vigente, got %v", got)
	}
}

// --- Cancelación de contexto del líder, sin que se propague a los esperadores ---

func TestRankingCacheGetOrCompute_LeaderCancellationDoesNotLeakToWaiter(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderStarted := make(chan struct{})
	leaderErrCh := make(chan error, 1)
	go func() {
		_, err := cache.GetOrCompute(leaderCtx, key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(leaderStarted)
			<-leaderCtx.Done()
			return nil, fmt.Errorf("query players: %w", leaderCtx.Err())
		})
		leaderErrCh <- err
	}()
	<-leaderStarted

	waiterSubscribed := make(chan struct{})
	withWaiterSubscribedHook(t, func() { close(waiterSubscribed) })

	waiterValue := rankingValue(99)
	waiterDone := make(chan []dto.PlayerRankingItemResponse, 1)
	waiterErrCh := make(chan error, 1)
	go func() {
		got, err := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			return waiterValue, nil
		})
		waiterDone <- got
		waiterErrCh <- err
	}()
	<-waiterSubscribed

	cancelLeader()

	if leaderErr := <-leaderErrCh; !errors.Is(leaderErr, context.Canceled) {
		t.Fatalf("el líder debería recibir su propio error de contexto, got %v", leaderErr)
	}
	got, waiterErr := <-waiterDone, <-waiterErrCh
	if waiterErr != nil {
		t.Fatalf("B no debería heredar la cancelación de A, got %v", waiterErr)
	}
	if !reflect.DeepEqual(got, waiterValue) {
		t.Fatalf("B debería haber recalculado con su propio contexto, got %v", got)
	}
}

func TestRankingCacheGetOrCompute_LeaderDeadlineExceededDoesNotLeakToWaiter(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	leaderCtx := newFakeDeadlineContext()
	leaderStarted := make(chan struct{})
	leaderErrCh := make(chan error, 1)
	go func() {
		_, err := cache.GetOrCompute(leaderCtx, key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(leaderStarted)
			<-leaderCtx.Done()
			return nil, fmt.Errorf("query players: %w", leaderCtx.Err())
		})
		leaderErrCh <- err
	}()
	<-leaderStarted

	waiterSubscribed := make(chan struct{})
	withWaiterSubscribedHook(t, func() { close(waiterSubscribed) })

	waiterValue := rankingValue(100)
	waiterDone := make(chan []dto.PlayerRankingItemResponse, 1)
	waiterErrCh := make(chan error, 1)
	go func() {
		got, err := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			return waiterValue, nil
		})
		waiterDone <- got
		waiterErrCh <- err
	}()
	<-waiterSubscribed // determinístico: recién ahora el waiter está enganchado

	leaderCtx.fireDeadlineExceeded() // provocado a propósito, sin esperar ningún timer

	if leaderErr := <-leaderErrCh; !errors.Is(leaderErr, context.DeadlineExceeded) {
		t.Fatalf("el líder debería recibir DeadlineExceeded, got %v", leaderErr)
	}
	got, waiterErr := <-waiterDone, <-waiterErrCh
	if waiterErr != nil {
		t.Fatalf("B no debería heredar el deadline de A, got %v", waiterErr)
	}
	if !reflect.DeepEqual(got, waiterValue) {
		t.Fatalf("B debería haber recalculado con su propio contexto, got %v", got)
	}
}

func TestRankingCacheGetOrCompute_WaiterContextCancellationUnblocksIndependently(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	leaderStarted := make(chan struct{})
	leaderRelease := make(chan struct{})
	go func() {
		_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(leaderStarted)
			<-leaderRelease
			return rankingValue(1), nil
		})
	}()
	<-leaderStarted

	waiterSubscribed := make(chan struct{})
	withWaiterSubscribedHook(t, func() { close(waiterSubscribed) })

	waiterCtx, cancelWaiter := context.WithCancel(context.Background())
	waiterErrCh := make(chan error, 1)
	go func() {
		_, err := cache.GetOrCompute(waiterCtx, key, func() ([]dto.PlayerRankingItemResponse, error) {
			t.Error("el waiter no debería ejecutar su propio compute mientras espera al líder")
			return nil, nil
		})
		waiterErrCh <- err
	}()
	<-waiterSubscribed

	cancelWaiter()

	if err := <-waiterErrCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("el waiter debería liberarse con su propio error de contexto, got %v", err)
	}

	close(leaderRelease)
}

// --- Mutaciones: durante, anidadas, simultáneas, sin dedup ---

func TestRankingCacheGetOrCompute_DuringMutationNeverHitsNorStores(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	cache.BeginMutation()
	defer cache.EndMutation()

	calls := 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}

	got1, err := cache.GetOrCompute(context.Background(), key, compute)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got1, rankingValue(1)) {
		t.Fatalf("got %v", got1)
	}

	got2, err := cache.GetOrCompute(context.Background(), key, compute)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got2, rankingValue(1)) {
		t.Fatalf("got %v", got2)
	}

	if calls != 2 {
		t.Fatalf("durante una mutación cada consulta debería recalcular, nunca pegarle al cache: compute se llamó %d veces, esperaba 2", calls)
	}
	if len(cache.entries) != 0 {
		t.Fatal("no debería haber quedado nada guardado mientras la mutación está activa")
	}
}

func TestRankingCacheGetOrCompute_CachingResumesAfterMutationEnds(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	cache.BeginMutation()
	_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
		return rankingValue(1), nil
	})
	cache.EndMutation()

	calls := 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}
	_, _ = cache.GetOrCompute(context.Background(), key, compute)
	_, _ = cache.GetOrCompute(context.Background(), key, compute)

	if calls != 1 {
		t.Fatalf("después de EndMutation, la segunda llamada debería ser un hit: compute se llamó %d veces, esperaba 1", calls)
	}
}

func TestRankingCacheGetOrCompute_OverlappingMutationsKeepCacheDisabledUntilBothEnd(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	cache.BeginMutation() // mutación A
	cache.BeginMutation() // mutación B, solapada

	cache.EndMutation() // termina A; B sigue activa

	calls := 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}
	_, _ = cache.GetOrCompute(context.Background(), key, compute)
	_, _ = cache.GetOrCompute(context.Background(), key, compute)

	if calls != 2 {
		t.Fatalf("con B todavía activa, el cache debería seguir deshabilitado: compute se llamó %d veces, esperaba 2", calls)
	}

	cache.EndMutation() // termina B, ya no quedan mutaciones activas

	calls = 0
	_, _ = cache.GetOrCompute(context.Background(), key, compute)
	_, _ = cache.GetOrCompute(context.Background(), key, compute)
	if calls != 1 {
		t.Fatalf("con ninguna mutación activa, debería volver a cachear: compute se llamó %d veces, esperaba 1", calls)
	}
}

func TestRankingCacheGetOrCompute_ComputationStartedBeforeMutationIsNotCachedAfter(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	leaderStarted := make(chan struct{})
	leaderRelease := make(chan struct{})
	leaderDone := make(chan struct{})
	go func() {
		defer close(leaderDone)
		_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(leaderStarted)
			<-leaderRelease
			return rankingValue(1), nil
		})
	}()
	<-leaderStarted

	cache.BeginMutation() // invalida mientras el cómputo de arriba sigue corriendo
	close(leaderRelease)
	<-leaderDone

	if len(cache.entries) != 0 {
		t.Fatal("el cómputo iniciado antes de BeginMutation no debería haber quedado cacheado")
	}
	cache.EndMutation()
}

func TestRankingCacheGetOrCompute_ComputationSpanningMutationEndIsNotCached(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	cache.BeginMutation()

	leaderStarted := make(chan struct{})
	leaderRelease := make(chan struct{})
	leaderDone := make(chan struct{})
	go func() {
		defer close(leaderDone)
		_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(leaderStarted)
			<-leaderRelease
			return rankingValue(1), nil
		})
	}()
	<-leaderStarted

	cache.EndMutation() // termina la mutación MIENTRAS el cómputo de arriba sigue corriendo
	close(leaderRelease)
	<-leaderDone

	if len(cache.entries) != 0 {
		t.Fatal("un cómputo que atraviesa el fin de la mutación no debería quedar cacheado")
	}
}

func TestRankingCacheGetOrCompute_OuterBracketPreventsGapBetweenInnerBrackets(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}

	cache.BeginMutation() // bracket exterior, simula el loop de SyncStatistics

	cache.BeginMutation() // "liga 1"
	cache.EndMutation()

	calls := 0
	_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	})
	if calls != 1 || len(cache.entries) != 0 {
		t.Fatalf("con el bracket exterior activo, entre ligas no debería quedar nada cacheado (calls=%d, entries=%d)", calls, len(cache.entries))
	}

	cache.BeginMutation() // "liga 2"
	cache.EndMutation()
	cache.EndMutation() // cierra el bracket exterior

	calls = 0
	compute := func() ([]dto.PlayerRankingItemResponse, error) {
		calls++
		return rankingValue(1), nil
	}
	_, _ = cache.GetOrCompute(context.Background(), key, compute)
	_, _ = cache.GetOrCompute(context.Background(), key, compute)
	if calls != 1 {
		t.Fatalf("tras cerrar el bracket exterior, la segunda llamada debería ser un hit, got %d llamadas", calls)
	}
}

func TestRankingCacheGetOrCompute_DuringMutationDoesNotDeduplicateInflight(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}
	cache.BeginMutation()

	aStarted := make(chan struct{})
	aRelease := make(chan struct{})
	go func() {
		_, _ = cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			close(aStarted)
			<-aRelease // A se queda bloqueado a propósito
			return rankingValue(1), nil
		})
	}()
	<-aStarted

	bValue := rankingValue(2)
	bDone := make(chan []dto.PlayerRankingItemResponse, 1)
	go func() {
		got, _ := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
			return bValue, nil
		})
		bDone <- got
	}()

	select {
	case got := <-bDone:
		if !reflect.DeepEqual(got, bValue) {
			t.Fatalf("B debería haber calculado su propio valor, got %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("B quedó esperando a A: durante la mutación no debería compartir inflight")
	}

	close(aRelease)
	cache.EndMutation()
}

func TestRankingCacheGetOrCompute_DuringMutationPanicStillHandled(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}
	cache.BeginMutation()
	defer cache.EndMutation()

	_, err := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
		panic("boom")
	})

	if !errors.Is(err, ErrRankingComputePanicked) {
		t.Fatalf("esperaba ErrRankingComputePanicked, got %v", err)
	}
	if len(cache.inflight) != 0 {
		t.Fatal("el camino sin cache no debería dejar nada registrado en inflight")
	}
}

func TestRankingCacheGetOrCompute_DuringMutationEachRequestUsesItsOwnContext(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)
	key := rankingCacheKey{sortOrder: "score_desc"}
	cache.BeginMutation()
	defer cache.EndMutation()

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, errA := cache.GetOrCompute(cancelledCtx, key, func() ([]dto.PlayerRankingItemResponse, error) {
		return nil, cancelledCtx.Err()
	})
	if !errors.Is(errA, context.Canceled) {
		t.Fatalf("A debería recibir su propio error de contexto, got %v", errA)
	}

	bValue := rankingValue(1)
	gotB, errB := cache.GetOrCompute(context.Background(), key, func() ([]dto.PlayerRankingItemResponse, error) {
		return bValue, nil
	})
	if errB != nil || !reflect.DeepEqual(gotB, bValue) {
		t.Fatalf("B no debería heredar nada de A: got (%v, %v)", gotB, errB)
	}
}

// --- Claves independientes ---

func TestRankingCacheKey_NoCollisionAcrossSeparatorLikeValues(t *testing.T) {
	cache := NewRankingCache(time.Minute, 10)

	keyA := rankingCacheKey{search: "a|b", league: ""}
	keyB := rankingCacheKey{search: "a", league: "b"}

	valueA := rankingValue(1)
	valueB := rankingValue(2)

	gotA, _ := cache.GetOrCompute(context.Background(), keyA, func() ([]dto.PlayerRankingItemResponse, error) {
		return valueA, nil
	})
	gotB, _ := cache.GetOrCompute(context.Background(), keyB, func() ([]dto.PlayerRankingItemResponse, error) {
		return valueB, nil
	})

	if reflect.DeepEqual(gotA, gotB) {
		t.Fatal("dos claves con los mismos bytes concatenados pero campos distintos no deberían colisionar")
	}
	if !reflect.DeepEqual(gotA, valueA) || !reflect.DeepEqual(gotB, valueB) {
		t.Fatalf("got A=%v B=%v", gotA, gotB)
	}
}

// forceInvalidateForTest expone la invalidación cruda (sin tocar el
// contador de mutaciones) para los tests que necesitan forzar un cambio de
// versión sin simular una mutación completa.
func (c *RankingCache) forceInvalidateForTest() {
	c.mu.Lock()
	c.invalidateLocked()
	c.mu.Unlock()
}
