package logger

import (
	"fmt"
	"os"
	"sync"
	"time"
)

const (
	dailyFilePrefix = "backend-"
	dailyFileSuffix = ".log"
	dailyDateLayout = "2006-01-02"
	logDirPerm      = 0o755
	logFilePerm     = 0o644
)

type dailyFileWriter struct {
	root     *os.Root
	file     *os.File
	onRotate func()
	dir      string
	date     string
	mu       sync.Mutex
}

func newDailyFileWriter(dir string, onRotate func()) *dailyFileWriter {
	return &dailyFileWriter{dir: dir, onRotate: onRotate}
}

func (w *dailyFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	date := time.Now().Format(dailyDateLayout)
	if w.file == nil || w.date != date {
		if err := w.open(date); err != nil {
			return 0, err
		}
	}

	return w.file.Write(p)
}

func (w *dailyFileWriter) ensureOpen(date string) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file != nil && w.date == date {
		return nil
	}

	return w.open(date)
}

func (w *dailyFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	var err error
	if w.file != nil {
		err = w.file.Close()
		w.file = nil
	}
	if w.root != nil {
		if closeErr := w.root.Close(); err == nil {
			err = closeErr
		}
		w.root = nil
	}

	return err
}

func (w *dailyFileWriter) open(date string) error {
	rotated := w.date != ""
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}

	if err := os.MkdirAll(w.dir, logDirPerm); err != nil {
		return fmt.Errorf("crear el directorio de logs %q: %w", w.dir, err)
	}

	if w.root == nil {
		root, err := os.OpenRoot(w.dir)
		if err != nil {
			return fmt.Errorf("abrir el directorio de logs %q: %w", w.dir, err)
		}
		w.root = root
	}

	name := dailyFilePrefix + date + dailyFileSuffix
	file, err := w.root.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, logFilePerm)
	if err != nil {
		return fmt.Errorf("abrir el archivo de logs %q: %w", name, err)
	}

	w.file = file
	w.date = date

	if rotated && w.onRotate != nil {
		go w.onRotate()
	}

	return nil
}
