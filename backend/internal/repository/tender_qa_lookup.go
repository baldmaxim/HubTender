package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Справочные чтения «Вопросов и уточнений»: якорь из перечня, пользователи, позиции.

// RegistryAnchor возвращает номер и реквизиты тендера для строки перечня.
// Реквизиты — из перечня, недостающие — из последней версии расчёта. Расчётный
// тендер не обязателен. Нет строки — QA_NOT_FOUND; нет номера — QA_NO_TENDER_NUMBER.
func (r *TenderQARepo) RegistryAnchor(ctx context.Context, registryID string) (*QAAnchor, error) {
	if !IsQAUUID(registryID) {
		return nil, NewQAError(QACodeNotFound, "Строка перечня не найдена")
	}
	var number, title, client, address *string
	err := r.pool.QueryRow(ctx,
		`SELECT tender_number, title, client_name, object_address FROM public.tender_registry WHERE id = $1::uuid`, registryID,
	).Scan(&number, &title, &client, &address)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NewQAError(QACodeNotFound, "Строка перечня не найдена")
	}
	if err != nil {
		return nil, fmt.Errorf("tenderQA.RegistryAnchor registry: %w", err)
	}
	num := ""
	if number != nil {
		num = NormalizeQANumber(*number)
	}
	if num == "" {
		return nil, NewQAError(QACodeNoTenderNumber, "В карточке не указан номер тендера")
	}
	a := QAAnchor{TenderNumber: num, ObjectAddress: address}
	if title != nil {
		a.Title = *title
	}
	if client != nil {
		a.ClientName = *client
	}
	var calcID, calcTitle, calcClient *string
	err = r.pool.QueryRow(ctx, `
		SELECT id::text, title, client_name
		FROM public.tenders
		WHERE btrim(tender_number) = $1
		ORDER BY COALESCE(version, 0) DESC, created_at DESC NULLS LAST, id
		LIMIT 1`, num).Scan(&calcID, &calcTitle, &calcClient)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("tenderQA.RegistryAnchor tender: %w", err)
	}
	if calcID != nil {
		a.HasCalcTender, a.CalcTenderID = true, calcID
		if a.Title == "" && calcTitle != nil {
			a.Title = *calcTitle
		}
		if a.ClientName == "" && calcClient != nil {
			a.ClientName = *calcClient
		}
	}
	return &a, nil
}

// QAUserFactsRow — активный пользователь с ролью и страницами; фильтр «участник»
// применяет сервис (правило доступа живёт там).
type QAUserFactsRow struct {
	QAUser
	RoleCode     string
	AllowedPages []byte
}

// ActiveUsers — одобренные пользователи с включённым доступом, по имени.
func (r *TenderQARepo) ActiveUsers(ctx context.Context) ([]QAUserFactsRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, full_name, role_code, allowed_pages
		FROM public.users
		WHERE access_status = 'approved' AND COALESCE(access_enabled, true)
		ORDER BY full_name, id`)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.ActiveUsers: %w", err)
	}
	defer rows.Close()
	out := []QAUserFactsRow{}
	for rows.Next() {
		var u QAUserFactsRow
		if err := rows.Scan(&u.ID, &u.FullName, &u.RoleCode, &u.AllowedPages); err != nil {
			return nil, fmt.Errorf("tenderQA.ActiveUsers scan: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SearchPositions — до 20 позиций заказчика ПОСЛЕДНЕЙ версии расчёта с этим
// номером тендера (для выбора позиции в вопросе); нет расчёта — пусто.
func (r *TenderQARepo) SearchPositions(ctx context.Context, tenderNumber, query string) ([]QAPosition, error) {
	args := []any{tenderNumber}
	cond := ""
	if s := strings.TrimSpace(query); s != "" {
		args = append(args, "%"+qaEscapeLike(s)+"%")
		cond = ` AND (cp.work_name ILIKE $2 OR cp.position_number::text ILIKE $2 OR cp.item_no ILIKE $2)`
	}
	rows, err := r.pool.Query(ctx, `
		SELECT cp.id::text, cp.position_number, cp.work_name
		FROM public.client_positions cp
		WHERE cp.tender_id = (
			SELECT t.id FROM public.tenders t
			WHERE btrim(t.tender_number) = $1
			ORDER BY COALESCE(t.version, 0) DESC, t.created_at DESC NULLS LAST, t.id
			LIMIT 1)`+cond+`
		ORDER BY cp.position_number, cp.id
		LIMIT 20`, args...)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.SearchPositions: %w", err)
	}
	defer rows.Close()
	out := []QAPosition{}
	for rows.Next() {
		var p QAPosition
		if err := rows.Scan(&p.ID, &p.PositionNumber, &p.WorkName); err != nil {
			return nil, fmt.Errorf("tenderQA.SearchPositions scan: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
