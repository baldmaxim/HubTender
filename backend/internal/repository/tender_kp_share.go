package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Внешние ссылки на файлы КП (docs/TENDER_KP.md, «Внешние ссылки»). В БД — только sha256
// токена (token_hash); срок и статус считаются по now() БД.

const (
	shareMaxUserAgentRunes = 500
	shareMaxIPRunes        = 64
)

// KPShareLink — ссылка в виде, который отдаёт список (JSON snake_case). Токена здесь нет.
type KPShareLink struct {
	ID            string     `json:"id"`
	ExpiresAt     time.Time  `json:"expires_at"`
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName *string    `json:"created_by_name"`
	RevokedAt     *time.Time `json:"revoked_at"`
	OpenCount     int        `json:"open_count"`
	LastOpenedAt  *time.Time `json:"last_opened_at"`
	CanRevoke     bool       `json:"can_revoke"`
	Status        string     `json:"status"` // active | expired | revoked

	CreatedBy string `json:"-"` // автор (users.id)
}

// KPShareTarget — результат поиска ссылки по токену: состояние и файл для отдачи.
type KPShareTarget struct {
	LinkID  string
	Revoked bool
	Expired bool
	File    *KPFileContent
}

// FileInTender — файл с таким id есть в тендере.
func (r *TenderKPRepo) FileInTender(ctx context.Context, tenderNumber, fileID string) (bool, error) {
	if !IsQAUUID(fileID) {
		return false, nil
	}
	var ok bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public.tender_kp_files
			WHERE id = $1::uuid AND btrim(tender_number) = $2)`, fileID, tenderNumber).Scan(&ok); err != nil {
		return false, fmt.Errorf("tenderKP.FileInTender: %w", err)
	}
	return ok, nil
}

// CreateShareLink создаёт ссылку на файл тендера; срок — now() + ttlDays по часам БД.
// found=false — файла нет в этом тендере.
func (r *TenderKPRepo) CreateShareLink(ctx context.Context, tenderNumber, fileID, tokenHash string, ttlDays int, createdBy string) (id string, expiresAt time.Time, found bool, err error) {
	if !IsQAUUID(fileID) {
		return "", time.Time{}, false, nil
	}
	err = r.pool.QueryRow(ctx, `
		INSERT INTO public.tender_kp_share_links (file_id, token_hash, expires_at, created_by)
		SELECT f.id, $3, now() + make_interval(days => $4::int), $5::uuid
		FROM public.tender_kp_files f
		WHERE f.id = $1::uuid AND btrim(f.tender_number) = $2
		RETURNING id::text, expires_at`,
		fileID, tenderNumber, tokenHash, ttlDays, createdBy).Scan(&id, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, false, nil
	}
	if err != nil {
		return "", time.Time{}, false, fmt.Errorf("tenderKP.CreateShareLink: %w", err)
	}
	return id, expiresAt.UTC(), true, nil
}

// ListShareLinks возвращает ссылки файла: новые сверху. Статус — по now() БД; revoked
// приоритетнее expired. CanRevoke проставляет сервис.
func (r *TenderKPRepo) ListShareLinks(ctx context.Context, fileID string) ([]KPShareLink, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT l.id::text, l.expires_at, l.created_at, u.full_name, l.revoked_at, l.open_count, l.last_opened_at,
			CASE WHEN l.revoked_at IS NOT NULL THEN 'revoked'
			     WHEN l.expires_at <= now() THEN 'expired'
			     ELSE 'active' END,
			l.created_by::text
		FROM public.tender_kp_share_links l
		LEFT JOIN public.users u ON u.id = l.created_by
		WHERE l.file_id = $1::uuid
		ORDER BY l.created_at DESC, l.id`, fileID)
	if err != nil {
		return nil, fmt.Errorf("tenderKP.ListShareLinks: %w", err)
	}
	defer rows.Close()
	out := []KPShareLink{}
	for rows.Next() {
		var l KPShareLink
		if err := rows.Scan(&l.ID, &l.ExpiresAt, &l.CreatedAt, &l.CreatedByName, &l.RevokedAt, &l.OpenCount,
			&l.LastOpenedAt, &l.Status, &l.CreatedBy); err != nil {
			return nil, fmt.Errorf("tenderKP.ListShareLinks scan: %w", err)
		}
		l.ExpiresAt, l.CreatedAt = l.ExpiresAt.UTC(), l.CreatedAt.UTC()
		l.RevokedAt, l.LastOpenedAt = utcPtr(l.RevokedAt), utcPtr(l.LastOpenedAt)
		out = append(out, l)
	}
	return out, rows.Err()
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// RevokeShareLink отзывает ссылку файла тендера. authorize получает автора ссылки и решает,
// можно ли отзывать (ошибка — отказ). found=false — файла или ссылки нет в этом тендере.
// Повторный отзыв ничего не меняет (revoked_at сохраняется).
func (r *TenderKPRepo) RevokeShareLink(ctx context.Context, tenderNumber, fileID, linkID, revokedBy string, authorize func(createdBy string) error) (bool, error) {
	if !IsQAUUID(fileID) || !IsQAUUID(linkID) {
		return false, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("tenderKP.RevokeShareLink begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var createdBy string
	var revoked bool
	err = tx.QueryRow(ctx, `
		SELECT l.created_by::text, l.revoked_at IS NOT NULL
		FROM public.tender_kp_share_links l
		JOIN public.tender_kp_files f ON f.id = l.file_id
		WHERE l.id = $1::uuid AND l.file_id = $2::uuid AND btrim(f.tender_number) = $3
		FOR UPDATE OF l`, linkID, fileID, tenderNumber).Scan(&createdBy, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("tenderKP.RevokeShareLink select: %w", err)
	}
	if err := authorize(createdBy); err != nil {
		return true, err
	}
	if revoked {
		return true, nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public.tender_kp_share_links SET revoked_at = now(), revoked_by = $2::uuid WHERE id = $1::uuid`,
		linkID, revokedBy); err != nil {
		return true, fmt.Errorf("tenderKP.RevokeShareLink update: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return true, fmt.Errorf("tenderKP.RevokeShareLink commit: %w", err)
	}
	return true, nil
}

// ShareByTokenHash ищет ссылку по sha256 токена; nil — такой нет. Отозванность и истечение
// считаются по now() БД; файл отдаётся независимо от состояния (решает вызывающий).
func (r *TenderKPRepo) ShareByTokenHash(ctx context.Context, tokenHash string) (*KPShareTarget, error) {
	var key string
	t := &KPShareTarget{}
	f, err := scanKPFile(r.pool.QueryRow(ctx, `
		SELECT `+kpFileCols+`, f.storage_key, l.id::text, l.revoked_at IS NOT NULL, l.expires_at <= now()
		FROM public.tender_kp_share_links l
		JOIN public.tender_kp_files f ON f.id = l.file_id
		LEFT JOIN public.users u ON u.id = f.created_by
		WHERE l.token_hash = $1`, tokenHash), &key, &t.LinkID, &t.Revoked, &t.Expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tenderKP.ShareByTokenHash: %w", err)
	}
	t.File = &KPFileContent{KPFile: f, Open: openerFor(r.files, &key)}
	return t, nil
}

// RecordShareOpen пишет открытие в журнал и увеличивает счётчик ссылки одним запросом.
func (r *TenderKPRepo) RecordShareOpen(ctx context.Context, linkID, ip, userAgent string) error {
	_, err := r.pool.Exec(ctx, `
		WITH ins AS (
			INSERT INTO public.tender_kp_share_opens (link_id, ip, user_agent)
			VALUES ($1::uuid, NULLIF($2, ''), NULLIF($3, ''))
		)
		UPDATE public.tender_kp_share_links
		SET open_count = open_count + 1, last_opened_at = now()
		WHERE id = $1::uuid`,
		linkID, SanitizeShareText(ip, shareMaxIPRunes), SanitizeShareText(userAgent, shareMaxUserAgentRunes))
	if err != nil {
		return fmt.Errorf("tenderKP.RecordShareOpen: %w", err)
	}
	return nil
}

// SanitizeShareText готовит клиентский текст к вставке: убирает невалидный UTF-8 и NUL
// (иначе insert падает), обрезает до maxRunes символов.
func SanitizeShareText(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", ""))
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	return string([]rune(s)[:maxRunes])
}
