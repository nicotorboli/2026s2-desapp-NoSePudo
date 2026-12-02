package service

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/dao"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
)

type p2pExpirationCountingRepository struct {
	calls atomic.Int64
}

func (r *p2pExpirationCountingRepository) ExpirePending(context.Context, time.Time) error {
	r.calls.Add(1)

	return nil
}

func TestP2PExpirationJobConstructorAplicaLosValoresPorDefecto(t *testing.T) {
	job := NewP2PExpirationJob(&p2pExpirationCountingRepository{}, nil, nil)

	if job.now == nil {
		t.Error("el reloj por defecto quedó nil")
	}
	if job.tick != 30*time.Second {
		t.Errorf("tick = %v, se esperaban 30 segundos", job.tick)
	}
	if job.done == nil {
		t.Error("el canal done no fue inicializado")
	}
	if job.started {
		t.Error("el job no debería arrancar iniciado")
	}
}

func TestP2PExpirationJobStartEsIdempotente(t *testing.T) {
	repo := &p2pExpirationCountingRepository{}
	job := NewP2PExpirationJob(repo, nil, nil)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	job.Start(ctx)
	job.Start(ctx)
	job.Stop()

	if calls := repo.calls.Load(); calls != 1 {
		t.Errorf("el repositorio recibió %d ticks, se esperaba 1", calls)
	}
}

func TestP2PExpirationJobStopAntesDeStartNoHaceNada(t *testing.T) {
	repo := &p2pExpirationCountingRepository{}
	job := NewP2PExpirationJob(repo, nil, nil)

	job.Stop()

	if calls := repo.calls.Load(); calls != 0 {
		t.Errorf("el repositorio recibió %d ticks sin haber arrancado", calls)
	}
}

func TestP2PExpirationJobStopDespuesDeStartTerminaYEsSeguroRepetirlo(t *testing.T) {
	repo := &p2pExpirationCountingRepository{}
	job := NewP2PExpirationJob(repo, nil, nil)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	job.Start(ctx)
	job.Stop()
	job.Stop()

	if calls := repo.calls.Load(); calls != 1 {
		t.Errorf("el repositorio recibió %d ticks, se esperaba el tick inmediato", calls)
	}
}

func TestP2PExpirationJobTickOnceRegistraElFalloDelRepositorio(t *testing.T) {
	repo := repository.NewContainer(nil, dao.NewContainer(nil)).P2P

	var buffer bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buffer, nil))
	job := NewP2PExpirationJob(repo, nil, logger)

	job.tickOnce(t.Context())

	logged := buffer.String()
	if !strings.Contains(logged, "failed to expire pending p2p sessions") {
		t.Errorf("el log no registró el fallo del job: %s", logged)
	}
	if !strings.Contains(logged, repository.ErrP2PDatabaseNil.Error()) {
		t.Errorf("el log no incluyó la causa del repositorio: %s", logged)
	}
}

func TestP2PExpirationJobRepiteElTickMientrasSigueActivo(t *testing.T) {
	repo := &p2pExpirationCountingRepository{}
	job := NewP2PExpirationJob(repo, nil, nil)
	job.tick = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	job.Start(ctx)

	deadline := time.Now().Add(5 * time.Second)
	for repo.calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if calls := repo.calls.Load(); calls < 2 {
		t.Fatalf("el job sólo ejecutó %d ticks, se esperaba al menos 2", calls)
	}

	job.Stop()
}
