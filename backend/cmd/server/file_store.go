package main

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/su10/hubtender/backend/internal/config"
	"github.com/su10/hubtender/backend/internal/storage"
)

const fileStorePingTimeout = 10 * time.Second

// buildFileStore создаёт S3-хранилище файлов. nil — S3 выключен (нет S3_BUCKET/ключей)
// или клиент не создался: тогда файлы остаются в bytea. Секреты в лог не попадают.
func buildFileStore(ctx context.Context, cfg *config.Config) *storage.Storage {
	if !cfg.S3.Enabled() {
		log.Info().Msg("S3 выключен: файлы хранятся в БД (bytea)")
		return nil
	}
	fs, err := storage.NewFromConfig(ctx, cfg.S3)
	if err != nil {
		log.Error().Err(err).Msg("S3 не инициализирован, файлы остаются в БД (bytea)")
		return nil
	}
	log.Info().Msgf("S3 включён: bucket=%s, prefix=%s", cfg.S3.Bucket, fs.Prefix())
	// Связность проверяем один раз и только пишем в лог: недоступный S3 не должен ронять старт.
	pingCtx, cancel := context.WithTimeout(ctx, fileStorePingTimeout)
	defer cancel()
	if err := fs.Ping(pingCtx); err != nil {
		log.Warn().Err(err).Msg("S3: проверка связности не прошла (загрузка файлов отдаст 502, пока хранилище недоступно)")
	}
	return fs
}
