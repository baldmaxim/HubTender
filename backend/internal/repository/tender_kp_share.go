package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/tenderkp"
)

// Внешние ссылки на файлы КП (docs/TENDER_KP.md, «Внешние ссылки»). В БД — sha256 токена
// (token_hash); сам токен (token) — только у постоянной ссылки. expires_at NULL — бессрочно;
// срок и статус считаются по now() БД.

const (
	shareMaxUserAgentRunes = 500
	shareMaxIPRunes        = 64
)

// KPShareLink — ссылка в виде, который отдаёт список (JSON snake_case). Токена здесь нет.
type KPShareLink struct {
	ID            string     `json:"id"`
	URL           *string    `json:"url"`        // адрес живой постоянной ссылки (заполняет сервис)
	ExpiresAt     *time.Time `json:"expires_at"` // nil — бессрочно
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName *string    `json:"created_by_name"`
	RevokedAt     *time.Time `json:"revoked_at"`
	OpenCount     int        `json:"open_count"`
	LastOpenedAt  *time.Time `json:"last_opened_at"`
	CanRevoke     bool       `json:"can_revoke"`
	Status        string     `json:"status"` // active | expired | revoked

	CreatedBy string  `json:"-"` // автор (users.id)
	Token     *string `json:"-"` // токен живой постоянной ссылки; наружу — только в составе URL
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

// CreateShareLink создаёт ссылку со сроком на файл тендера; срок — now() + ttlDays по часам БД.
// Постоянные ссылки — EnsurePermanentLinks. found=false — файла нет в этом тендере.
func (r *TenderKPRepo) CreateShareLink(ctx context.Context, tenderNumber, fileID, tokenHash string, ttlDays int, createdBy string) (id string, expiresAt *time.Time, found bool, err error) {
	if !IsQAUUID(fileID) {
		return "", nil, false, nil
	}
	err = r.pool.QueryRow(ctx, `
		INSERT INTO public.tender_kp_share_links (file_id, token_hash, expires_at, created_by)
		SELECT f.id, $3, now() + make_interval(days => $4::int), $5::uuid
		FROM public.tender_kp_files f
		WHERE f.id = $1::uuid AND btrim(f.tender_number) = $2
		RETURNING id::text, expires_at`,
		fileID, tenderNumber, tokenHash, ttlDays, createdBy).Scan(&id, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, fmt.Errorf("tenderKP.CreateShareLink: %w", err)
	}
	return id, utcPtr(expiresAt), true, nil
}

// KPPermanentLink — живая постоянная ссылка файла.
type KPPermanentLink struct {
	FileID string
	LinkID string
	Token  string
}

// EnsurePermanentLinks возвращает постоянные ссылки файлов тендера, создавая недостающие.
// fileIDs == nil — все файлы тендера; чужие и отсутствующие файлы в ответ не попадают.
// Автор ссылки — автор файла, у перенесённого (автора нет) — userID. Три отдельных запроса
// без общей транзакции: параллельный вызов, проигравший ON CONFLICT, читает ссылку победителя.
func (r *TenderKPRepo) EnsurePermanentLinks(ctx context.Context, tenderNumber string, fileIDs []string, userID string) ([]KPPermanentLink, error) {
	missing, err := r.filesWithoutPermanentLink(ctx, tenderNumber, fileIDs)
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		tokens := make([]string, len(missing))
		hashes := make([]string, len(missing))
		for i := range missing {
			if tokens[i], hashes[i], err = tenderkp.NewShareToken(); err != nil {
				return nil, fmt.Errorf("tenderKP.EnsurePermanentLinks token: %w", err)
			}
		}
		// ORDER BY — одинаковый порядок вставки у параллельных вызовов (без взаимоблокировок).
		if _, err := r.pool.Exec(ctx, `
			INSERT INTO public.tender_kp_share_links (file_id, token, token_hash, expires_at, created_by)
			SELECT f.id, t.token, t.hash, NULL, COALESCE(f.created_by, $5::uuid)
			FROM unnest($2::text[], $3::text[], $4::text[]) AS t(file_id, token, hash)
			JOIN public.tender_kp_files f ON f.id = t.file_id::uuid AND btrim(f.tender_number) = $1
			ORDER BY f.id
			ON CONFLICT (file_id) WHERE token IS NOT NULL AND revoked_at IS NULL DO NOTHING`,
			tenderNumber, missing, tokens, hashes, userID); err != nil {
			return nil, fmt.Errorf("tenderKP.EnsurePermanentLinks insert: %w", err)
		}
	}
	rows, err := r.pool.Query(ctx, `
		SELECT f.id::text, l.id::text, l.token
		FROM public.tender_kp_files f
		JOIN public.tender_kp_share_links l ON l.file_id = f.id AND l.token IS NOT NULL AND l.revoked_at IS NULL
		WHERE btrim(f.tender_number) = $1 AND ($2::text[] IS NULL OR f.id = ANY($2::text[]::uuid[]))
		ORDER BY f.folder, lower(f.file_name), f.id`, tenderNumber, fileIDs)
	if err != nil {
		return nil, fmt.Errorf("tenderKP.EnsurePermanentLinks select: %w", err)
	}
	defer rows.Close()
	out := []KPPermanentLink{}
	for rows.Next() {
		var l KPPermanentLink
		if err := rows.Scan(&l.FileID, &l.LinkID, &l.Token); err != nil {
			return nil, fmt.Errorf("tenderKP.EnsurePermanentLinks scan: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// filesWithoutPermanentLink — id файлов тендера (всех или из списка) без живой постоянной ссылки.
func (r *TenderKPRepo) filesWithoutPermanentLink(ctx context.Context, tenderNumber string, fileIDs []string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT f.id::text
		FROM public.tender_kp_files f
		WHERE btrim(f.tender_number) = $1 AND ($2::text[] IS NULL OR f.id = ANY($2::text[]::uuid[]))
			AND NOT EXISTS (SELECT 1 FROM public.tender_kp_share_links l
				WHERE l.file_id = f.id AND l.token IS NOT NULL AND l.revoked_at IS NULL)
		ORDER BY f.id`, tenderNumber, fileIDs)
	if err != nil {
		return nil, fmt.Errorf("tenderKP.filesWithoutPermanentLink: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("tenderKP.filesWithoutPermanentLink scan: %w", err)
	}
	return ids, nil
}

// ListShareLinks возвращает ссылки файла: новые сверху. Статус — по now() БД; revoked
// приоритетнее expired. CanRevoke проставляет сервис.
func (r *TenderKPRepo) ListShareLinks(ctx context.Context, fileID string) ([]KPShareLink, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT l.id::text, l.expires_at, l.created_at, u.full_name, l.revoked_at, l.open_count, l.last_opened_at,
			CASE WHEN l.revoked_at IS NOT NULL THEN 'revoked'
			     WHEN l.expires_at <= now() THEN 'expired'
			     ELSE 'active' END,
			l.created_by::text,
			CASE WHEN l.revoked_at IS NULL THEN l.token END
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
			&l.LastOpenedAt, &l.Status, &l.CreatedBy, &l.Token); err != nil {
			return nil, fmt.Errorf("tenderKP.ListShareLinks scan: %w", err)
		}
		l.CreatedAt = l.CreatedAt.UTC()
		l.ExpiresAt, l.RevokedAt, l.LastOpenedAt = utcPtr(l.ExpiresAt), utcPtr(l.RevokedAt), utcPtr(l.LastOpenedAt)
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
		SELECT `+kpFileCols+`, f.storage_key, l.id::text, l.revoked_at IS NOT NULL, COALESCE(l.expires_at <= now(), false)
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
