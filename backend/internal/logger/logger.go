package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

type correlationIDKey struct{}

var CorrelationIDContextKey = correlationIDKey{}

type contextHandler struct {
	slog.Handler
}

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if ctx != nil {
		if correlationID, ok := ctx.Value(CorrelationIDContextKey).(string); ok && correlationID != "" {
			r.AddAttrs(slog.String("correlation_id", correlationID))
		}
	}
	return h.Handler.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithGroup(name)}
}

type nopCloser struct{}

func (nopCloser) Close() error {
	return nil
}

type archiver struct {
	dir        string
	keepMonths int
	mu         sync.Mutex
}

func (a *archiver) runAsync() {
	go a.run()
}

func (a *archiver) run() {
	if !a.mu.TryLock() {
		return
	}
	defer a.mu.Unlock()

	if err := archiveExpiredMonths(a.dir, a.keepMonths, time.Now()); err != nil {
		fmt.Fprintf(os.Stderr, "archivar logs mensuales: %v\n", err)
	}
}

func Init(level slog.Level, dir string, keepMonths int) (*slog.Logger, io.Closer, error) {
	console := zerolog.ConsoleWriter{Out: os.Stdout}

	if dir == "" {
		return newLogger(console), nopCloser{}, nil
	}

	if err := os.MkdirAll(dir, logDirPerm); err != nil {
		return nil, nil, fmt.Errorf("crear el directorio de logs %q: %w", dir, err)
	}

	maintenance := &archiver{dir: dir, keepMonths: keepMonths}
	file := newDailyFileWriter(dir, maintenance.runAsync)
	if err := file.ensureOpen(time.Now().Format(dailyDateLayout)); err != nil {
		_ = file.Close()
		return nil, nil, fmt.Errorf("abrir el archivo de logs en %q: %w", dir, err)
	}
	maintenance.runAsync()

	return newLogger(zerolog.MultiLevelWriter(file, console)), file, nil
}

func newLogger(writer io.Writer) *slog.Logger {
	zl := zerolog.New(writer).With().Timestamp().Logger()
	baseHandler := zerolog.NewSlogHandler(zl)
	handler := &contextHandler{Handler: baseHandler}
	return slog.New(handler)
}

func NewLog() *slog.Logger {
	return newLogger(zerolog.ConsoleWriter{Out: os.Stdout})
}
