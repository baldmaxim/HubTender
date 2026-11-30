package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/storage"
)

// TenderQARepo — «Вопросы и уточнения» по тендеру (public.tender_qa_*).
// Все методы принимают btrim-номер тендера (tender_number, без версии): его
// допустимость проверяет слой services через ResolveTenderNumber.
type TenderQARepo struct {
	pool  *pgxpool.Pool
	files *storage.Storage // nil — S3 выключен, файлы в bytea
}

// SetFileStore подключает S3 (nil — выключить).
func (r *TenderQARepo) SetFileStore(files *storage.Storage) { r.files = files }

// NewTenderQARepo creates a TenderQARepo.
func NewTenderQARepo(pool *pgxpool.Pool) *TenderQARepo {
	return &TenderQARepo{pool: pool}
}

var qaUUIDRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsQAUUID сообщает, что строка — корректный UUID (иначе pg вернёт 22P02 → 500).
func IsQAUUID(s string) bool { return qaUUIDRe.MatchString(s) }

// QAUserFacts — роль и страницы пользователя для решения о доступе.
type QAUserFacts struct {
	RoleCode     string
	AllowedPages []byte
}

// UserFacts читает роль и allowed_pages; ok=false — пользователя нет.
func (r *TenderQARepo) UserFacts(ctx context.Context, userID string) (QAUserFacts, bool, error) {
	var f QAUserFacts
	if !IsQAUUID(userID) {
		return f, false, nil
	}
	err := r.pool.QueryRow(ctx,
		`SELECT role_code, allowed_pages FROM public.users WHERE id = $1::uuid`, userID,
	).Scan(&f.RoleCode, &f.AllowedPages)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, false, nil
	}
	if err != nil {
		return f, false, fmt.Errorf("tenderQA.UserFacts: %w", err)
	}
	return f, true, nil
}

// NormalizeQANumber — номер тендера из пути: btrim.
func NormalizeQANumber(s string) string { return strings.TrimSpace(s) }

// ResolveTenderNumber возвращает btrim-номер, если он есть в перечне
// (tender_registry.tender_number) или среди расчётных тендеров
// (tenders.tender_number); "" — такого тендера нет.
func (r *TenderQARepo) ResolveTenderNumber(ctx context.Context, raw string) (string, error) {
	num := NormalizeQANumber(raw)
	if num == "" {
		return "", nil
	}
	var ok bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public.tender_registry WHERE btrim(tender_number) = $1)
		    OR EXISTS (SELECT 1 FROM public.tenders WHERE btrim(tender_number) = $1)`, num,
	).Scan(&ok); err != nil {
		return "", fmt.Errorf("tenderQA.ResolveTenderNumber: %w", err)
	}
	if !ok {
		return "", nil
	}
	return num, nil
}

// withQATx выполняет fn в транзакции с app.user_id (для аудита триггеров).
func (r *TenderQARepo) withQATx(ctx context.Context, userID string, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("tenderQA begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ft := &qaFileTx{files: r.files}
	qaFileTxs.Store(tx, ft)
	defer qaFileTxs.Delete(tx)
	if err := setAuditUser(ctx, tx, userID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		ft.onRollback()
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		ft.onRollback()
		return fmt.Errorf("tenderQA commit: %w", err)
	}
	ft.onCommit()
	return nil
}

// qaLockTender берёт транзакционную advisory-блокировку на выдачу номеров
// тендера. Отдельный оператор ДО чтения max(seq).
func qaLockTender(ctx context.Context, q Querier, tenderNumber string) error {
	if _, err := q.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtext('tender_qa:' || $1::text))`, tenderNumber); err != nil {
		return fmt.Errorf("tenderQA lock: %w", err)
	}
	return nil
}

// Таблицы, для которых выдаются номера (белый список для qaNextSeq).
const (
	qaSeqQuestions      = "tender_qa_questions"
	qaSeqClarifications = "tender_qa_clarifications"
)

// qaNextSeq возвращает max(seq)+1 по тендеру; вызывать под qaLockTender.
func qaNextSeq(ctx context.Context, q Querier, table, tenderNumber string) (int, error) {
	switch table {
	case qaSeqQuestions, qaSeqClarifications:
	default:
		return 0, fmt.Errorf("tenderQA: неизвестная таблица номеров %q", table)
	}
	var n int
	if err := q.QueryRow(ctx,
		`SELECT COALESCE(MAX(seq), 0) + 1 FROM public.`+table+` WHERE tender_number = $1`, tenderNumber,
	).Scan(&n); err != nil {
		return 0, fmt.Errorf("tenderQA next seq: %w", err)
	}
	return n, nil
}

// qaAudit пишет запись журнала в той же транзакции.
func qaAudit(ctx context.Context, q Querier, tenderNumber, entityType, entityID, action, userID string, details map[string]any) error {
	var raw []byte
	if details != nil {
		b, err := json.Marshal(details)
		if err != nil {
			return fmt.Errorf("tenderQA audit details: %w", err)
		}
		raw = b
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO public.tender_qa_audit (tender_number, entity_type, entity_id, action, user_id, details)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, NULLIF($5, '')::uuid, $6::jsonb)`,
		tenderNumber, entityType, entityID, action, userID, raw); err != nil {
		return fmt.Errorf("tenderQA audit: %w", err)
	}
	return nil
}
