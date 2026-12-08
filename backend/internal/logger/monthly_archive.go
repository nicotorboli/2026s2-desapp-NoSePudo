package logger

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	monthLayout        = "2006-01"
	archiveSuffix      = ".log.gz"
	archiveTempSuffix  = ".log.gz.tmp"
	minKeepMonths      = 1
	firstDayOfMonthDay = 1
)

func archiveExpiredMonths(dir string, keepMonths int, now time.Time) error {
	if keepMonths < minKeepMonths {
		keepMonths = minKeepMonths
	}

	months, err := dailyLogsByMonth(dir)
	if err != nil {
		return err
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("abrir el directorio de logs %q: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	cutoff := time.Date(now.Year(), now.Month(), firstDayOfMonthDay, 0, 0, 0, 0, now.Location()).
		AddDate(0, -(keepMonths - 1), 0)

	keys := make([]string, 0, len(months))
	for month := range months {
		keys = append(keys, month)
	}
	sort.Strings(keys)

	for _, month := range keys {
		firstDay, ok := monthFirstDay(month, now.Location())
		if !ok || !firstDay.Before(cutoff) {
			continue
		}
		if err := archiveMonth(root, month, months[month]); err != nil {
			return err
		}
	}

	return nil
}

func dailyLogsByMonth(dir string) (map[string][]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("listar el directorio de logs %q: %w", dir, err)
	}

	months := make(map[string][]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		month, ok := monthOfDailyLog(entry.Name())
		if !ok {
			continue
		}
		months[month] = append(months[month], entry.Name())
	}

	for _, days := range months {
		sort.Strings(days)
	}

	return months, nil
}

func monthOfDailyLog(name string) (string, bool) {
	if !strings.HasPrefix(name, dailyFilePrefix) || !strings.HasSuffix(name, dailyFileSuffix) {
		return "", false
	}

	date := strings.TrimSuffix(strings.TrimPrefix(name, dailyFilePrefix), dailyFileSuffix)
	if _, err := time.Parse(dailyDateLayout, date); err != nil {
		return "", false
	}

	return date[:len(monthLayout)], true
}

func monthFirstDay(month string, location *time.Location) (time.Time, bool) {
	parsed, err := time.Parse(monthLayout, month)
	if err != nil {
		return time.Time{}, false
	}

	return time.Date(parsed.Year(), parsed.Month(), firstDayOfMonthDay, 0, 0, 0, 0, location), true
}

func archiveMonth(root *os.Root, month string, days []string) (err error) {
	tmpName := dailyFilePrefix + month + archiveTempSuffix
	finalName := dailyFilePrefix + month + archiveSuffix

	file, err := root.OpenFile(tmpName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, logFilePerm)
	if err != nil {
		return fmt.Errorf("crear el archivo temporal %q: %w", tmpName, err)
	}
	defer func() {
		if file != nil {
			if closeErr := file.Close(); err == nil && closeErr != nil {
				err = fmt.Errorf("cerrar el archivo temporal %q: %w", tmpName, closeErr)
			}
		}
		if err != nil {
			_ = root.Remove(tmpName)
		}
	}()

	if err = copyExistingArchive(root, finalName, file); err != nil {
		return err
	}
	if err = compressDailyLogs(file, root, days); err != nil {
		return err
	}
	if err = file.Sync(); err != nil {
		return fmt.Errorf("sincronizar el archivo temporal %q: %w", tmpName, err)
	}
	if err = file.Close(); err != nil {
		return fmt.Errorf("cerrar el archivo temporal %q: %w", tmpName, err)
	}
	file = nil

	if err = root.Rename(tmpName, finalName); err != nil {
		return fmt.Errorf("renombrar el archivo comprimido %q: %w", finalName, err)
	}

	for _, day := range days {
		_ = root.Remove(day)
	}

	return nil
}

func copyExistingArchive(root *os.Root, finalName string, destination io.Writer) error {
	source, err := root.Open(finalName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("abrir el archivo comprimido %q: %w", finalName, err)
	}
	defer func() { _ = source.Close() }()

	if _, err = io.Copy(destination, source); err != nil {
		return fmt.Errorf("copiar el archivo comprimido %q: %w", finalName, err)
	}

	return nil
}

func compressDailyLogs(destination io.Writer, root *os.Root, days []string) (err error) {
	compressor := gzip.NewWriter(destination)
	defer func() {
		if closeErr := compressor.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("comprimir los logs mensuales: %w", closeErr)
		}
	}()

	for _, day := range days {
		if err = appendDailyLog(compressor, root, day); err != nil {
			return err
		}
	}

	return nil
}

func appendDailyLog(destination io.Writer, root *os.Root, name string) error {
	source, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("abrir el archivo de logs %q: %w", name, err)
	}
	defer func() { _ = source.Close() }()

	if _, err = io.Copy(destination, source); err != nil {
		return fmt.Errorf("comprimir el archivo de logs %q: %w", name, err)
	}

	return nil
}
