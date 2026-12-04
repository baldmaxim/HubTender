package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/storage"
	"github.com/su10/hubtender/backend/internal/tenderkp"
)

// «КП тендера» (docs/TENDER_KP.md). Доступ — как у «Вопросов и уточнений»:
// участник читает, скачивает и загружает; удаляет автор файла или координатор.

// KPMaxFileBytes — предел размера файла КП (300 МиБ).
const KPMaxFileBytes = 300 << 20

// Коды ошибок раздела (поле code ответа).
const (
	KPCodeFileExists      = "kp_file_exists"
	KPCodeBadRequest      = "kp_bad_request"
	KPCodeNotFound        = "kp_not_found"
	KPCodeTooLarge        = "kp_too_large"
	KPCodeStorageDisabled = "kp_storage_disabled"
)

// KPError — ошибка домена с HTTP-статусом (403/404 доступа приходят как QAError).
type KPError struct {
	Status  int
	Code    string
	Message string
}

func (e *KPError) Error() string { return e.Message }

func kpErr(status int, code, msg string) *KPError {
	return &KPError{Status: status, Code: code, Message: msg}
}

// TenderKPService — бизнес-логика «КП тендера».
type TenderKPService struct {
	qa      *TenderQAService
	repo    *repository.TenderKPRepo
	baseURL string // публичный адрес портала для внешних ссылок (без хвостового /)
	// shareBaseURL — отдельный домен внешних ссылок (без хвостового /); пусто — baseURL + KPSharePath.
	shareBaseURL string
}

// NewTenderKPService creates a TenderKPService; qa даёт проверку доступа и номера тендера.
func NewTenderKPService(qa *TenderQAService, repo *repository.TenderKPRepo) *TenderKPService {
	return &TenderKPService{qa: qa, repo: repo}
}

// Open проверяет доступ (403) и номер тендера (404) — как в «Вопросах и уточнениях».
func (s *TenderKPService) Open(ctx context.Context, p QAPrincipal, tenderNumber string) (*QASession, error) {
	return s.qa.Open(ctx, p, tenderNumber)
}

// StorageEnabled — S3 включён (иначе загрузка отвечает 503).
func (s *TenderKPService) StorageEnabled() bool { return s.repo.FileStore().Enabled() }

// StorageDisabledError — 503: файловое хранилище выключено.
func StorageDisabledError() error {
	return kpErr(http.StatusServiceUnavailable, KPCodeStorageDisabled, "Файловое хранилище выключено, загрузка недоступна")
}

// FileTooLargeError — 413.
func FileTooLargeError() error {
	return kpErr(http.StatusRequestEntityTooLarge, KPCodeTooLarge, "Файл больше 300 МБ")
}

// BadRequestError — 400 с текстом для пользователя.
func BadRequestError(msg string) error { return kpErr(http.StatusBadRequest, KPCodeBadRequest, msg) }

// KPCanDelete — правило удаления: автор файла или координатор. Перенесённые
// (created_by NULL) — только координатор.
func KPCanDelete(actor QAActor, f repository.KPFile) bool {
	if actor.IsCoordinator {
		return true
	}
	return f.CreatedBy != nil && actor.UserID != "" && *f.CreatedBy == actor.UserID
}

// KPList — ответ GET …/files.
type KPList struct {
	CanUpload bool                `json:"can_upload"`
	Files     []repository.KPFile `json:"files"`
}

// List возвращает файлы тендера с флагами прав вызывающего.
func (s *TenderKPService) List(ctx context.Context, sess *QASession) (*KPList, error) {
	files, err := s.repo.List(ctx, sess.TenderNumber)
	if err != nil {
		return nil, err
	}
	for i := range files {
		files[i].CanDelete = KPCanDelete(sess.Actor, files[i])
	}
	return &KPList{CanUpload: sess.Actor.IsParticipant, Files: files}, nil
}

// CheckFree — 409, если в разделе уже есть файл с таким именем (дешёвая проверка до заливки).
func (s *TenderKPService) CheckFree(ctx context.Context, sess *QASession, folder, fileName string) error {
	exists, err := s.repo.Exists(ctx, sess.TenderNumber, folder, fileName)
	if err != nil {
		return err
	}
	if exists {
		return errKPExists()
	}
	return nil
}

func errKPExists() error {
	return kpErr(http.StatusConflict, KPCodeFileExists, "В этом разделе уже есть файл с таким именем")
}

// KPUploadInput — файл, уже принятый во временное хранилище. Folder и FileName нормализованы.
type KPUploadInput struct {
	Folder   string
	FileName string
	Mime     string
	Body     io.Reader // с начала файла, длиной Size
	Size     int64
	SHA256   string
}

// Upload кладёт файл в S3 и вставляет строку; при любой неудаче вставки объект удаляется.
func (s *TenderKPService) Upload(ctx context.Context, sess *QASession, in KPUploadInput) (*repository.KPFile, error) {
	files := s.repo.FileStore()
	if !files.Enabled() {
		return nil, StorageDisabledError()
	}
	if err := s.CheckFree(ctx, sess, in.Folder, in.FileName); err != nil {
		return nil, err
	}
	key := files.NewKey(storage.AreaKPFiles, sess.TenderNumber, in.FileName)
	if err := files.Put(ctx, key, in.Mime, in.Body, in.Size); err != nil {
		if errors.Is(err, storage.ErrUnavailable) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", storage.ErrUnavailable, err)
	}
	f, err := s.repo.Create(ctx, repository.KPFileInput{
		TenderNumber: sess.TenderNumber, Folder: in.Folder, FileName: in.FileName, Mime: in.Mime,
		SizeBytes: in.Size, SHA256: in.SHA256, StorageKey: key, Origin: "portal", CreatedBy: sess.Actor.UserID,
	})
	if err != nil {
		files.DeleteQuiet(key)
		if errors.Is(err, repository.ErrKPFileExists) {
			return nil, errKPExists()
		}
		return nil, err
	}
	f.CanDelete = KPCanDelete(sess.Actor, *f)
	return f, nil
}

// Download отдаёт файл; чужого тендера или нет — 404.
func (s *TenderKPService) Download(ctx context.Context, sess *QASession, id string) (*repository.KPFileContent, error) {
	f, err := s.repo.Get(ctx, sess.TenderNumber, id)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, kpErr(http.StatusNotFound, KPCodeNotFound, "Файл не найден")
	}
	return f, nil
}

// Delete удаляет файл (автор или координатор); объект в S3 — после удаления строки.
func (s *TenderKPService) Delete(ctx context.Context, sess *QASession, id string) error {
	found, err := s.repo.Delete(ctx, sess.TenderNumber, id, func(f repository.KPFile) error {
		if !KPCanDelete(sess.Actor, f) {
			return QAForbiddenError("Удалить файл может автор или координатор")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return kpErr(http.StatusNotFound, KPCodeNotFound, "Файл не найден")
	}
	return nil
}

// KPNormalizeUpload нормализует раздел и имя файла; ошибка — готовый 400.
func KPNormalizeUpload(folderRaw, fileNameRaw string) (folder, fileName string, err error) {
	if folder, err = tenderkp.NormalizeFolder(folderRaw); err != nil {
		return "", "", BadRequestError(err.Error())
	}
	if fileName, err = tenderkp.NormalizeFileName(fileNameRaw); err != nil {
		return "", "", BadRequestError(err.Error())
	}
	return folder, fileName, nil
}
