package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Запись вопросов: создание и транзакционная мутация с оптимистичной блокировкой.

type qaNowT struct{}

// QANow — значение колонки «текущее время БД» в QAQuestionMutation.Set.
var QANow = qaNowT{}

// Колонки tender_qa_questions, которые разрешено задавать из сервиса.
var qaQuestionSettable = map[string]bool{
	"status": true, "responsible_id": true, "responsible_name": true,
	"section": true, "doc_cipher": true, "doc_sheet": true, "basis": true, "doc_link": true,
	"external_note": true, "internal_note": true, "parent_question_id": true, "client_position_id": true,
	"decision_text": true, "decision_by": true, "decision_at": true, "acknowledged": true,
	"accounted_in_calc": true, "accounted_at": true, "accounted_by": true, "accounted_note": true,
	"return_reason": true, "withdraw_reason": true, "closed_at": true, "closed_by": true,
	"current_version": true,
}

// Колонки версии вопроса.
var qaVersionSettable = map[string]bool{
	"text": true, "section": true, "doc_cipher": true, "doc_sheet": true, "basis": true, "external_note": true,
}

var qaUUIDColumns = map[string]bool{
	"responsible_id": true, "parent_question_id": true, "client_position_id": true,
	"decision_by": true, "accounted_by": true, "closed_by": true,
}

// qaSetClause строит «col = $n, …» в детерминированном порядке; неизвестная колонка — ошибка.
func qaSetClause(set map[string]any, allowed map[string]bool, args *[]any) (string, error) {
	keys := make([]string, 0, len(set))
	for k := range set {
		if !allowed[k] {
			return "", fmt.Errorf("tenderQA: колонка %q не разрешена", k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if _, isNow := set[k].(qaNowT); isNow {
			parts = append(parts, k+" = now()")
			continue
		}
		*args = append(*args, set[k])
		ph := "$" + strconv.Itoa(len(*args))
		if qaUUIDColumns[k] {
			ph += "::uuid"
		}
		parts = append(parts, k+" = "+ph)
	}
	return strings.Join(parts, ", "), nil
}

// QAAuditSpec — запись журнала, которую нужно сделать вместе с мутацией.
type QAAuditSpec struct {
	Action  string
	Details map[string]any
}

// QAQuestionFacts — заблокированная строка вопроса и производные факты.
type QAQuestionFacts struct {
	Q QAQuestion
	// Текущая версия входит в живой (не отменённый) пакет / в пакет «сформирован».
	LiveInPackage   bool
	FormedInPackage bool
	HasAnswers      bool
}

// QAQuestionMutation — результат решения сервиса.
type QAQuestionMutation struct {
	Set        map[string]any // колонки вопроса
	VersionSet map[string]any // колонки ТЕКУЩЕЙ версии (правка до отправки)
	NewVersion map[string]any // не nil — вставить версию current+1 (text обязателен)
	Audits     []QAAuditSpec
}

// QAQuestionCreate — данные нового вопроса.
type QAQuestionCreate struct {
	Direction string
	Status    string
	Text      string
	// section, doc_cipher, doc_sheet, basis, doc_link, external_note, internal_note,
	// responsible_id, responsible_name, parent_question_id, client_position_id.
	Fields map[string]any
}

// qaValidateRefs проверяет ссылки вопроса: ответственный существует, родитель —
// вопрос того же тендера, позиция — позиция любой версии с тем же tender_number.
func qaValidateRefs(ctx context.Context, q Querier, tenderNumber, selfID string, set map[string]any) error {
	str := func(k string) string {
		s, _ := set[k].(string)
		return s
	}
	check := func(key, sql, msg string, args ...any) error {
		if str(key) == "" {
			return nil
		}
		var ok bool
		if err := q.QueryRow(ctx, sql, args...).Scan(&ok); err != nil {
			return fmt.Errorf("tenderQA.validateRefs %s: %w", key, err)
		}
		if !ok {
			return NewQAError(QACodeValidation, msg)
		}
		return nil
	}
	if id := str("responsible_id"); id != "" {
		if err := check("responsible_id", `SELECT EXISTS (SELECT 1 FROM public.users WHERE id = $1::uuid)`,
			"Ответственный не найден", id); err != nil {
			return err
		}
	}
	if id := str("parent_question_id"); id != "" {
		if id == selfID {
			return NewQAError(QACodeValidation, "Вопрос не может быть родителем самого себя")
		}
		if err := check("parent_question_id", `SELECT EXISTS (SELECT 1 FROM public.tender_qa_questions
			WHERE id = $1::uuid AND tender_number = $2)`,
			"Родительский вопрос не найден в этом тендере", id, tenderNumber); err != nil {
			return err
		}
	}
	if id := str("client_position_id"); id != "" {
		if err := check("client_position_id", `SELECT EXISTS (
			SELECT 1 FROM public.client_positions cp
			JOIN public.tenders t ON t.id = cp.tender_id
			WHERE cp.id = $1::uuid
			  AND btrim(t.tender_number) = $2)`,
			"Позиция не относится к этому тендеру", id, tenderNumber); err != nil {
			return err
		}
	}
	return nil
}

// qaAppendInsertFields дописывает в списки INSERT поля из fields (в порядке имён).
func qaAppendInsertFields(fields map[string]any, allowed map[string]bool, cols, phs []string, args []any) ([]string, []string, []any, error) {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		if !allowed[k] {
			return nil, nil, nil, fmt.Errorf("tenderQA: колонка %q не разрешена", k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, fields[k])
		ph := "$" + strconv.Itoa(len(args))
		if qaUUIDColumns[k] {
			ph += "::uuid"
		}
		cols = append(cols, k)
		phs = append(phs, ph)
	}
	return cols, phs, args, nil
}

// createQuestionTx вставляет вопрос и версию 1 в открытой транзакции; возвращает id.
func createQuestionTx(ctx context.Context, tx pgx.Tx, tenderNumber, userID string, in QAQuestionCreate) (string, error) {
	if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
		return "", err
	}
	seq, err := qaNextSeq(ctx, tx, qaSeqQuestions, tenderNumber)
	if err != nil {
		return "", err
	}
	if err := qaValidateRefs(ctx, tx, tenderNumber, "", in.Fields); err != nil {
		return "", err
	}

	cols := []string{"tender_number", "seq", "direction", "status", "author_id", "created_by", "updated_by"}
	args := []any{tenderNumber, seq, in.Direction, in.Status, userID, userID, userID}
	phs := []string{"$1", "$2", "$3", "$4", "NULLIF($5, '')::uuid", "NULLIF($6, '')::uuid", "NULLIF($7, '')::uuid"}
	cols, phs, args, err = qaAppendInsertFields(in.Fields, qaQuestionSettable, cols, phs, args)
	if err != nil {
		return "", err
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO public.tender_qa_questions (`+strings.Join(cols, ", ")+`)
		VALUES (`+strings.Join(phs, ", ")+`) RETURNING id::text`, args...).Scan(&id); err != nil {
		return "", fmt.Errorf("tenderQA.createQuestion insert: %w", err)
	}
	str := func(k string) *string {
		if s, ok := in.Fields[k].(string); ok {
			return &s
		}
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.tender_qa_question_versions
			(question_id, version_no, text, section, doc_cipher, doc_sheet, basis, external_note, created_by)
		VALUES ($1::uuid, 1, $2, $3, $4, $5, $6, $7, NULLIF($8, '')::uuid)`,
		id, in.Text, str("section"), str("doc_cipher"), str("doc_sheet"), str("basis"), str("external_note"), userID); err != nil {
		return "", fmt.Errorf("tenderQA.createQuestion version: %w", err)
	}
	if err := qaAudit(ctx, tx, tenderNumber, "question", id, "question.create", userID,
		map[string]any{"seq": seq, "status": in.Status, "direction": in.Direction}); err != nil {
		return "", err
	}
	return id, nil
}

// CreateQuestion создаёт вопрос (номер — под advisory-блокировкой тендера).
func (r *TenderQARepo) CreateQuestion(ctx context.Context, tenderNumber, userID string, in QAQuestionCreate) (*QAQuestionItem, error) {
	var item *QAQuestionItem
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		id, err := createQuestionTx(ctx, tx, tenderNumber, userID, in)
		if err != nil {
			return err
		}
		item, err = questionItem(ctx, tx, tenderNumber, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

// MutateQuestion блокирует вопрос, проверяет row_version (иначе QA_CONFLICT с
// актуальной записью в Current), передаёт факты в fn и применяет результат.
// Вопроса нет в этом тендере — QA_NOT_FOUND.
func (r *TenderQARepo) MutateQuestion(ctx context.Context, tenderNumber, questionID, userID string, rowVersion int,
	fn func(QAQuestionFacts) (*QAQuestionMutation, error)) (*QAQuestionItem, error) {
	if !IsQAUUID(questionID) {
		return nil, NewQAError(QACodeNotFound, "Вопрос не найден")
	}
	var item *QAQuestionItem
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		facts, err := lockQuestion(ctx, tx, tenderNumber, questionID)
		if err != nil {
			return err
		}
		if facts.Q.RowVersion != rowVersion {
			cur, err := questionItem(ctx, tx, tenderNumber, questionID)
			if err != nil {
				return err
			}
			e := NewQAError(QACodeConflict, "Запись изменил другой пользователь")
			e.Current = cur
			return e
		}
		m, err := fn(*facts)
		if err != nil {
			return err
		}
		if err := applyQuestionMutation(ctx, tx, tenderNumber, userID, facts, m); err != nil {
			return err
		}
		item, err = questionItem(ctx, tx, tenderNumber, questionID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func lockQuestion(ctx context.Context, tx pgx.Tx, tenderNumber, questionID string) (*QAQuestionFacts, error) {
	q, err := scanQAQuestion(tx.QueryRow(ctx,
		qaQuestionSelect+` WHERE q.id = $1::uuid AND q.tender_number = $2 FOR UPDATE OF q`, questionID, tenderNumber))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NewQAError(QACodeNotFound, "Вопрос не найден")
	}
	if err != nil {
		return nil, fmt.Errorf("tenderQA.lockQuestion: %w", err)
	}
	f := &QAQuestionFacts{Q: q}
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(bool_or(true), false), COALESCE(bool_or(p.status = 'formed'), false)
		FROM public.tender_qa_package_items i
		JOIN public.tender_qa_packages p ON p.id = i.package_id
		JOIN public.tender_qa_question_versions v ON v.id = i.question_version_id
		WHERE i.question_id = $1::uuid AND i.active AND v.version_no = $2`,
		questionID, q.CurrentVersion).Scan(&f.LiveInPackage, &f.FormedInPackage); err != nil {
		return nil, fmt.Errorf("tenderQA.lockQuestion package: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_answer_questions WHERE question_id = $1::uuid)`,
		questionID).Scan(&f.HasAnswers); err != nil {
		return nil, fmt.Errorf("tenderQA.lockQuestion answers: %w", err)
	}
	return f, nil
}

func applyQuestionMutation(ctx context.Context, tx pgx.Tx, tenderNumber, userID string, f *QAQuestionFacts, m *QAQuestionMutation) error {
	if m == nil {
		return nil
	}
	set := make(map[string]any, len(m.Set)+1)
	for k, v := range m.Set {
		set[k] = v
	}
	if err := qaValidateRefs(ctx, tx, tenderNumber, f.Q.ID, set); err != nil {
		return err
	}
	if m.NewVersion != nil {
		set["current_version"] = f.Q.CurrentVersion + 1
	}
	args := []any{f.Q.ID, userID}
	clause, err := qaSetClause(set, qaQuestionSettable, &args)
	if err != nil {
		return err
	}
	if clause != "" {
		clause += ", "
	}
	if _, err := tx.Exec(ctx, `UPDATE public.tender_qa_questions SET `+clause+
		`row_version = row_version + 1, updated_at = now(), updated_by = NULLIF($2, '')::uuid
		WHERE id = $1::uuid`, args...); err != nil {
		return fmt.Errorf("tenderQA.mutate update: %w", err)
	}
	if len(m.VersionSet) > 0 {
		vargs := []any{f.Q.ID, f.Q.CurrentVersion}
		vclause, err := qaSetClause(m.VersionSet, qaVersionSettable, &vargs)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE public.tender_qa_question_versions SET `+vclause+
			` WHERE question_id = $1::uuid AND version_no = $2`, vargs...); err != nil {
			return fmt.Errorf("tenderQA.mutate version update: %w", err)
		}
	}
	if m.NewVersion != nil {
		str := func(k string) *string {
			if s, ok := m.NewVersion[k].(string); ok {
				return &s
			}
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.tender_qa_question_versions
				(question_id, version_no, text, section, doc_cipher, doc_sheet, basis, external_note, created_by)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, '')::uuid)`,
			f.Q.ID, f.Q.CurrentVersion+1, str("text"), str("section"), str("doc_cipher"), str("doc_sheet"),
			str("basis"), str("external_note"), userID); err != nil {
			return fmt.Errorf("tenderQA.mutate new version: %w", err)
		}
	}
	for _, a := range m.Audits {
		if err := qaAudit(ctx, tx, tenderNumber, "question", f.Q.ID, a.Action, userID, a.Details); err != nil {
			return err
		}
	}
	return nil
}
