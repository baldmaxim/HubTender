package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/rs/zerolog/log"
)

const bestEffortTimeout = 15 * time.Second

// PutBytes кладёт data под новым ключом `<prefix><area>/<scope>/<uuid><ext>` и возвращает ключ.
// Ошибка уже обёрнута в ErrUnavailable.
func (s *Storage) PutBytes(ctx context.Context, area, scope, fileName, contentType string, data []byte) (string, error) {
	key := s.NewKey(area, scope, fileName)
	if err := s.Put(ctx, key, contentType, bytes.NewReader(data), int64(len(data))); err != nil {
		if errors.Is(err, ErrUnavailable) {
			return "", err
		}
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return key, nil
}

// ReadAll читает объект целиком (для внутренних потребителей: разбор xlsx, сборка пакета).
func (s *Storage) ReadAll(ctx context.Context, key string) ([]byte, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("%w: S3 выключен, а в БД есть storage_key", ErrUnavailable)
	}
	body, _, _, err := s.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer body.Close() //nolint:errcheck
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("%w: read: %v", ErrUnavailable, err)
	}
	return data, nil
}

// Open открывает объект для потоковой отдачи. Выключенный S3 при наличии ключа — ErrUnavailable.
func (s *Storage) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if !s.Enabled() {
		return nil, 0, fmt.Errorf("%w: S3 выключен, а в БД есть storage_key", ErrUnavailable)
	}
	body, size, _, err := s.Get(ctx, key)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, 0, fmt.Errorf("%w: объект %s отсутствует в хранилище", ErrUnavailable, key)
		}
		return nil, 0, err
	}
	return body, size, nil
}

// DeleteQuiet удаляет объекты best-effort: ошибки только в лог. Безопасно на nil и пустых ключах.
func (s *Storage) DeleteQuiet(keys ...string) {
	if !s.Enabled() {
		return
	}
	for _, k := range keys {
		if k == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), bestEffortTimeout)
		if err := s.Delete(ctx, k); err != nil {
			log.Warn().Err(err).Str("key", k).Msg("storage: не удалось удалить объект (остаётся в бакете)")
		}
		cancel()
	}
}
