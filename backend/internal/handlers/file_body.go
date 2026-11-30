package handlers

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/rs/zerolog/log"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/storage"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// Отдача файла: байты из bytea либо потоком из S3 (docs/RUNTIME_ENV.md).

// storageUnavailableMsg — понятный клиенту текст при сбое файлового хранилища.
const storageUnavailableMsg = "Файловое хранилище временно недоступно, повторите попытку позже"

// fileBody — тело файла: data (bytea) или открытый поток из S3.
type fileBody struct {
	data   []byte
	stream io.ReadCloser
	size   int64
}

// openFileBody открывает поток из S3 (если есть open); иначе тело — data.
// Вызывать ДО установки заголовков ответа: при ошибке клиент получит чистый 502.
func openFileBody(r *http.Request, data []byte, open repository.FileOpener) (fileBody, error) {
	if open == nil {
		return fileBody{data: data, size: int64(len(data))}, nil
	}
	stream, size, err := open(r.Context())
	if err != nil {
		return fileBody{}, err
	}
	return fileBody{stream: stream, size: size}, nil
}

func (b fileBody) close() {
	if b.stream != nil {
		_ = b.stream.Close()
	}
}

// send пишет Content-Length, статус 200 и тело; заголовки типа/имени уже выставлены.
func (b fileBody) send(w http.ResponseWriter) {
	defer b.close()
	w.Header().Set("Content-Length", strconv.FormatInt(b.size, 10))
	w.WriteHeader(http.StatusOK)
	if b.stream == nil {
		_, _ = w.Write(b.data)
		return
	}
	_, _ = io.Copy(w, b.stream)
}

// isStorageErr — сбой файлового хранилища.
func isStorageErr(err error) bool {
	return errors.Is(err, storage.ErrUnavailable)
}

// storageProblem логирует сбой хранилища и возвращает 502 с понятным текстом.
func storageProblem(err error, detail string) *apierr.Problem {
	log.Error().Err(err).Str("op", detail).Msg("file storage failure")
	return apierr.New(http.StatusBadGateway, "Bad Gateway", storageUnavailableMsg)
}
