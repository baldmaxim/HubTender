package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/tenderkp"
)

// Внешние ссылки на файлы КП (docs/TENDER_KP.md, «Внешние ссылки»). Создавать и смотреть ссылки
// может участник «КП тендера»; отзывать — автор ссылки или координатор.

// Публичное открытие: ссылки нет / отозвана / истекла (handler отвечает 404 / 410 без деталей).
var (
	ErrKPShareNotFound = errors.New("kp share link not found")
	ErrKPShareRevoked  = errors.New("kp share link revoked")
	ErrKPShareExpired  = errors.New("kp share link expired")
)

// KPSharePath — короткий публичный путь, который попадает в url ссылки; токен дописывается в конец.
// Запасной длинный путь — /api/v1/public/kp-share/{token} (тот же обработчик).
const KPSharePath = "/k/"

// WithBaseURL задаёт публичный адрес портала (cfg.AppBaseURL) для url внешних ссылок.
// Пусто — url относительный (путь без хоста).
func (s *TenderKPService) WithBaseURL(base string) *TenderKPService {
	s.baseURL = strings.TrimRight(strings.TrimSpace(base), "/")
	return s
}

// WithShareBaseURL задаёт отдельный домен внешних ссылок (cfg.KPShareBaseURL): url = base + "/" + токен.
// Пусто — прежняя схема WithBaseURL + KPSharePath + токен.
func (s *TenderKPService) WithShareBaseURL(base string) *TenderKPService {
	s.shareBaseURL = strings.TrimRight(strings.TrimSpace(base), "/")
	return s
}

// shareURL собирает публичный url ссылки по токену.
func (s *TenderKPService) shareURL(token string) string {
	if s.shareBaseURL != "" {
		return s.shareBaseURL + "/" + token
	}
	return s.baseURL + KPSharePath + token
}

// KPShareCreated — ответ POST …/share-links. Токен виден только здесь.
type KPShareCreated struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// KPShareList — ответ GET …/share-links.
type KPShareList struct {
	Items []repository.KPShareLink `json:"items"`
}

// KPSharedFile — файл, открытый по внешней ссылке.
type KPSharedFile struct {
	LinkID string
	File   *repository.KPFileContent
}

// KPCanRevokeShare — отзыв: автор ссылки или координатор.
func KPCanRevokeShare(actor QAActor, createdBy string) bool {
	if actor.IsCoordinator {
		return true
	}
	return actor.UserID != "" && createdBy == actor.UserID
}

func errKPFileNotFound() error {
	return kpErr(http.StatusNotFound, KPCodeNotFound, "Файл не найден")
}

// CreateShareLink создаёт ссылку на файл тендера; ttlDays — 1, 7 или 30 (иное — 400).
func (s *TenderKPService) CreateShareLink(ctx context.Context, sess *QASession, fileID string, ttlDays int) (*KPShareCreated, error) {
	if !tenderkp.ValidShareTTL(ttlDays) {
		return nil, BadRequestError("ttl_days: допустимы значения 1, 7 и 30")
	}
	token, hash, err := tenderkp.NewShareToken()
	if err != nil {
		return nil, err
	}
	id, expires, found, err := s.repo.CreateShareLink(ctx, sess.TenderNumber, fileID, hash, ttlDays, sess.Actor.UserID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errKPFileNotFound()
	}
	return &KPShareCreated{ID: id, URL: s.shareURL(token), ExpiresAt: expires}, nil
}

// ListShareLinks возвращает ссылки файла тендера с флагом прав вызывающего.
func (s *TenderKPService) ListShareLinks(ctx context.Context, sess *QASession, fileID string) (*KPShareList, error) {
	ok, err := s.repo.FileInTender(ctx, sess.TenderNumber, fileID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errKPFileNotFound()
	}
	items, err := s.repo.ListShareLinks(ctx, fileID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].CanRevoke = KPCanRevokeShare(sess.Actor, items[i].CreatedBy)
	}
	return &KPShareList{Items: items}, nil
}

// RevokeShareLink отзывает ссылку (автор или координатор); повторный отзыв — без ошибки.
func (s *TenderKPService) RevokeShareLink(ctx context.Context, sess *QASession, fileID, linkID string) error {
	found, err := s.repo.RevokeShareLink(ctx, sess.TenderNumber, fileID, linkID, sess.Actor.UserID, func(createdBy string) error {
		if !KPCanRevokeShare(sess.Actor, createdBy) {
			return QAForbiddenError("Отозвать ссылку может автор или координатор")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return kpErr(http.StatusNotFound, KPCodeNotFound, "Ссылка не найдена")
	}
	return nil
}

// OpenShared находит файл по токену внешней ссылки: ErrKPShareNotFound (формат/нет такой),
// ErrKPShareRevoked, ErrKPShareExpired. Отозванная важнее истёкшей.
func (s *TenderKPService) OpenShared(ctx context.Context, token string) (*KPSharedFile, error) {
	if !tenderkp.ValidShareToken(token) {
		return nil, ErrKPShareNotFound
	}
	t, err := s.repo.ShareByTokenHash(ctx, tenderkp.HashShareToken(token))
	if err != nil {
		return nil, err
	}
	switch {
	case t == nil:
		return nil, ErrKPShareNotFound
	case t.Revoked:
		return nil, ErrKPShareRevoked
	case t.Expired:
		return nil, ErrKPShareExpired
	}
	return &KPSharedFile{LinkID: t.LinkID, File: t.File}, nil
}

// RecordShareOpen журналирует открытие ссылки (ip и user agent санитизирует репозиторий).
func (s *TenderKPService) RecordShareOpen(ctx context.Context, linkID, ip, userAgent string) error {
	return s.repo.RecordShareOpen(ctx, linkID, ip, userAgent)
}
