package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Импорт ответов заказчика (§3, §5–§7): только координатор. Excel и письма превращаются в
// строки предпросмотра; в ответы они попадают только через confirm.

const (
	qaMaxEmailRunes     = 100000
	qaMaxPatchQuestions = 50
	qaMaxConfirmRows    = 1000
)

func qaSHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// QAImportDetected — автоопределённые шапка и колонки листа (индексы колонок 0-based, -1 — нет).
type QAImportDetected struct {
	HeaderRow int            `json:"header_row"`
	Columns   map[string]int `json:"columns"`
}

// QAImportSheet — предпросмотр листа загруженной книги.
type QAImportSheet struct {
	Name        string           `json:"name"`
	RowsPreview [][]string       `json:"rows_preview"`
	Detected    QAImportDetected `json:"detected"`
}

// QAXlsxUpload — ответ POST …/imports/xlsx.
type QAXlsxUpload struct {
	Source            repository.QASource `json:"source"`
	Duplicate         bool                `json:"duplicate"`
	Sheets            []QAImportSheet     `json:"sheets"`
	DetectedPackageID *string             `json:"detected_package_id"`
	PackageNote       string              `json:"package_note"`
}

// QAImportResponse — источник со строками и пояснением по пакету (ответ parse и email).
type QAImportResponse struct {
	Source      repository.QASource      `json:"source"`
	Rows        []repository.QAImportRow `json:"rows"`
	PackageNote string                   `json:"package_note"`
}

// QAImportEmailResponse — ответ POST …/imports/email.
type QAImportEmailResponse struct {
	QAImportResponse
	Duplicate bool `json:"duplicate"`
}

// QAImportEmailRequest — тело POST …/imports/email.
type QAImportEmailRequest struct {
	From       string `json:"from"`
	Subject    string `json:"subject"`
	EmailDate  string `json:"email_date"`
	ReceivedAt string `json:"received_at"`
	Link       string `json:"link"`
	MessageID  string `json:"message_id"`
	Text       string `json:"text"`
	PackageID  string `json:"package_id"`
}

// QAImportParseRequest — тело POST …/imports/{sid}/parse (для письма достаточно package_id).
type QAImportParseRequest struct {
	Sheet     string         `json:"sheet"`
	HeaderRow int            `json:"header_row"`
	Columns   map[string]int `json:"columns"`
	PackageID string         `json:"package_id"`
}

// qaWorkbookErr: слишком большой файл — 413, остальное (не xlsx, лимиты листов/строк) — 422.
func qaWorkbookErr(err error) error {
	if errors.Is(err, qaxlsx.ErrFileTooLarge) {
		return repository.NewQAError(repository.QACodeTooLarge, err.Error())
	}
	return qaValidation("%s", err.Error())
}

// UploadImportXlsx принимает ответный Excel: сохраняет источник (повтор того же файла — тот же
// источник, duplicate=true) и отдаёт предпросмотр листов с автоопределёнными шапкой и колонками.
func (s *TenderQAService) UploadImportXlsx(ctx context.Context, sess *QASession, fileName string, data []byte) (*QAXlsxUpload, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, qaValidation("Файл пустой")
	}
	if len(data) > QAMaxAttachmentBytes {
		return nil, repository.NewQAError(repository.QACodeTooLarge, "Файл больше 15 МБ")
	}
	wb, err := qaxlsx.OpenWorkbook(data, qaxlsx.DefaultLimits())
	if err != nil {
		return nil, qaWorkbookErr(err)
	}
	defer wb.Close() //nolint:errcheck

	out := &QAXlsxUpload{Sheets: []QAImportSheet{}}
	for _, p := range wb.SheetsPreview() {
		prev := p.Rows
		if prev == nil {
			prev = [][]string{}
		}
		out.Sheets = append(out.Sheets, QAImportSheet{
			Name: p.Name, RowsPreview: prev, Detected: QAImportDetected{HeaderRow: p.Detected.HeaderRow, Columns: p.Detected.Columns},
		})
	}
	if pub := wb.DetectPackagePublicID(); pub != "" {
		pkg, err := s.repo.PackageByPublicID(ctx, sess.TenderNumber, pub)
		if err != nil {
			return nil, err
		}
		switch {
		case pkg == nil:
			out.PackageNote = fmt.Sprintf("ID пакета %s не относится к этому тендеру — игнорирован", pub)
		case pkg.Status == repository.QAPackageCancelled:
			out.PackageNote = fmt.Sprintf("Пакет №%d (%s) отменён — ID пакета в файле игнорирован", pkg.Number, pkg.PublicID)
		default:
			out.DetectedPackageID = &pkg.ID
		}
	}
	sid, dup, err := s.repo.CreateSource(ctx, sess.TenderNumber, sess.Actor.UserID, repository.QASourceInput{
		Kind: repository.QASourceXlsx, ContentSHA256: qaSHA256Hex(data), FileName: QASanitizeFileName(fileName), FileContent: data,
	})
	if err != nil {
		return nil, err
	}
	src, err := s.repo.GetSource(ctx, sess.TenderNumber, sid)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Источник не найден")
	}
	out.Source, out.Duplicate = *src, dup
	return out, nil
}

// CreateImportEmail принимает письмо с ответом (только текст): повтор того же письма возвращает тот же
// источник, новое письмо делится на фрагменты и сопоставляется.
func (s *TenderQAService) CreateImportEmail(ctx context.Context, sess *QASession, req QAImportEmailRequest) (*QAImportEmailResponse, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	in, err := qaEmailSourceInput(req)
	if err != nil {
		return nil, err
	}
	pkgID := ""
	if req.PackageID != "" {
		if pkgID, err = qaSinglePackageID(req.PackageID); err != nil {
			return nil, err
		}
		// Пакет проверяется до сохранения источника: иначе негодный package_id оставил бы письмо без строк.
		pkg, err := s.repo.PackageByID(ctx, sess.TenderNumber, pkgID)
		if err != nil {
			return nil, err
		}
		switch {
		case pkg == nil:
			return nil, qaValidation("Пакет не найден в этом тендере")
		case pkg.Status == repository.QAPackageCancelled:
			return nil, qaValidation("Пакет №%d отменён", pkg.Number)
		}
	}
	sid, dup, err := s.repo.CreateSource(ctx, sess.TenderNumber, sess.Actor.UserID, in)
	if err != nil {
		return nil, err
	}
	note := ""
	if !dup {
		if note, err = s.parseEmailSource(ctx, sess, sid, in.EmailText, pkgID); err != nil {
			return nil, err
		}
	}
	detail, err := s.repo.GetImportDetail(ctx, sess.TenderNumber, sid)
	if err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Источник не найден")
	}
	return &QAImportEmailResponse{
		QAImportResponse: QAImportResponse{Source: detail.Source, Rows: detail.Rows, PackageNote: note},
		Duplicate:        dup,
	}, nil
}

func qaSinglePackageID(raw string) (string, error) {
	ids, err := qaNormalizeUUIDs("package_id", []string{raw})
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

func qaEmailSourceInput(req QAImportEmailRequest) (repository.QASourceInput, error) {
	text := QACleanText(req.Text)
	if text == "" {
		return repository.QASourceInput{}, qaValidation("Поле text обязательно")
	}
	if len([]rune(text)) > qaMaxEmailRunes {
		return repository.QASourceInput{}, repository.NewQAError(repository.QACodeTooLarge, "Текст письма длиннее 100 000 символов")
	}
	in := repository.QASourceInput{
		Kind: repository.QASourceEmail, EmailText: text,
		EmailFrom: QACleanText(req.From), EmailSubject: QACleanText(req.Subject),
		EmailLink: strings.TrimSpace(req.Link), EmailMessageID: QACleanText(req.MessageID),
	}
	for field, v := range map[string]struct {
		val string
		max int
	}{"from": {in.EmailFrom, qaMaxShort}, "subject": {in.EmailSubject, 1000}, "link": {in.EmailLink, 2000}, "message_id": {in.EmailMessageID, qaMaxShort}} {
		if len([]rune(v.val)) > v.max {
			return in, qaValidation("Поле %s: не больше %d символов", field, v.max)
		}
	}
	if l := strings.ToLower(in.EmailLink); l != "" && !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		return in, qaValidation("Поле link: ссылка должна начинаться с http:// или https://")
	}
	var err error
	if in.EmailDate, err = parseQAMoment("email_date", req.EmailDate); err != nil {
		return in, err
	}
	if in.ReceivedAt, err = parseQAMoment("received_at", req.ReceivedAt); err != nil {
		return in, err
	}
	date := ""
	if in.EmailDate != nil {
		date = in.EmailDate.UTC().Format("2006-01-02T15:04:05Z")
	}
	in.ContentSHA256 = qaSHA256Hex([]byte(qamatch.Normalize(text) + "|" + strings.ToLower(in.EmailFrom) + "|" + date))
	return in, nil
}

// parseEmailSource делит письмо на фрагменты и пересобирает строки; возвращает пояснение по пакету.
func (s *TenderQAService) parseEmailSource(ctx context.Context, sess *QASession, sid, text, explicitPkg string) (string, error) {
	frags := qamatch.SplitEmail(text)
	note := ""
	err := s.repo.ReplaceImportRows(ctx, sess.TenderNumber, sess.Actor.UserID, sid, repository.QAParseSourceUpdate{},
		func(mc *repository.QAMatchContext) (*repository.QAParseResult, error) {
			pkgID, n, err := qaResolvePackage(mc, explicitPkg, qaPackageIDRe.FindString(text))
			if err != nil {
				return nil, err
			}
			note = n
			return &repository.QAParseResult{PackageID: pkgID, Rows: qaBuildEmailDrafts(frags, mc, pkgID)}, nil
		})
	return note, err
}

var qaColumnRoles = []string{qaxlsx.ColFormNo, qaxlsx.ColExternalID, qaxlsx.ColQuestion, qaxlsx.ColRef, qaxlsx.ColAnswer}

func qaParseColumns(in map[string]int) (map[string]int, error) {
	cols := make(map[string]int, len(qaColumnRoles))
	for _, role := range qaColumnRoles {
		cols[role] = -1
		if v, ok := in[role]; ok {
			if v < -1 || v > 200 {
				return nil, qaValidation("Колонка %s: индекс вне диапазона", role)
			}
			cols[role] = v
		}
	}
	if cols[qaxlsx.ColAnswer] < 0 {
		return nil, qaValidation("Укажите колонку с ответом")
	}
	if cols[qaxlsx.ColFormNo] < 0 && cols[qaxlsx.ColExternalID] < 0 && cols[qaxlsx.ColQuestion] < 0 {
		return nil, qaValidation("Укажите хотя бы одну колонку для сопоставления: номер, ID строки или вопрос")
	}
	return cols, nil
}

// ParseImport (пере)собирает строки предпросмотра: pending-строки заменяются, подтверждённые остаются.
// Для Excel нужны лист, строка шапки и колонки; для письма — только необязательный package_id.
func (s *TenderQAService) ParseImport(ctx context.Context, sess *QASession, sid string, req QAImportParseRequest) (*QAImportResponse, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	st, err := s.repo.SourceState(ctx, sess.TenderNumber, sid)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Источник не найден")
	}
	pkgID := ""
	if req.PackageID != "" {
		if pkgID, err = qaSinglePackageID(req.PackageID); err != nil {
			return nil, err
		}
	}
	note := ""
	if st.Kind == repository.QASourceEmail {
		if note, err = s.parseEmailSource(ctx, sess, sid, st.EmailText, pkgID); err != nil {
			return nil, err
		}
	} else if note, err = s.parseXlsxSource(ctx, sess, st, req, pkgID); err != nil {
		return nil, err
	}
	detail, err := s.repo.GetImportDetail(ctx, sess.TenderNumber, sid)
	if err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Источник не найден")
	}
	return &QAImportResponse{Source: detail.Source, Rows: detail.Rows, PackageNote: note}, nil
}

func (s *TenderQAService) parseXlsxSource(ctx context.Context, sess *QASession, st *repository.QASourceState,
	req QAImportParseRequest, explicitPkg string) (string, error) {
	if req.Sheet == "" || req.HeaderRow < 1 {
		return "", qaValidation("Укажите лист и номер строки шапки")
	}
	cols, err := qaParseColumns(req.Columns)
	if err != nil {
		return "", err
	}
	wb, err := qaxlsx.OpenWorkbook(st.FileContent, qaxlsx.DefaultLimits())
	if err != nil {
		return "", qaWorkbookErr(err)
	}
	defer wb.Close() //nolint:errcheck
	rows, err := wb.ReadAnswerRows(req.Sheet, req.HeaderRow, cols)
	if err != nil {
		return "", qaValidation("%s", err.Error())
	}
	detected := wb.DetectPackagePublicID()
	colMap, _ := json.Marshal(cols)
	sheet, header := req.Sheet, req.HeaderRow
	note := ""
	err = s.repo.ReplaceImportRows(ctx, sess.TenderNumber, sess.Actor.UserID, st.ID,
		repository.QAParseSourceUpdate{SheetName: &sheet, HeaderRow: &header, ColumnMap: colMap},
		func(mc *repository.QAMatchContext) (*repository.QAParseResult, error) {
			pkgID, n, err := qaResolvePackage(mc, explicitPkg, detected)
			if err != nil {
				return nil, err
			}
			note = n
			return &repository.QAParseResult{PackageID: pkgID,
				Rows: qaBuildXlsxDrafts(rows, sheet, cols[qaxlsx.ColQuestion], mc, pkgID)}, nil
		})
	return note, err
}

func (s *TenderQAService) ListImports(ctx context.Context, sess *QASession) ([]repository.QASource, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	return s.repo.ListImports(ctx, sess.TenderNumber)
}

func (s *TenderQAService) GetImport(ctx context.Context, sess *QASession, sid string) (*repository.QAImportDetail, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	d, err := s.repo.GetImport(ctx, sess.TenderNumber, sid)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Источник не найден")
	}
	return d, nil
}

// qaRawNullableUUID читает поле «uuid или null»; присутствует ли ключ, возвращается отдельно.
func qaRawNullableUUID(raw map[string]json.RawMessage, key string) (present bool, val string, err error) {
	v, ok := raw[key]
	if !ok {
		return false, "", nil
	}
	if string(v) == "null" {
		return true, "", nil
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return true, "", qaValidation("Поле %s: ожидается UUID или null", key)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return true, "", nil
	}
	ids, err := qaNormalizeUUIDs(key, []string{s})
	if err != nil {
		return true, "", err
	}
	return true, ids[0], nil
}

func qaRawEnum(raw map[string]json.RawMessage, key string, allowed ...string) (*string, error) {
	v, ok := raw[key]
	if !ok {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil || !qaInStatuses(s, allowed...) {
		return nil, qaValidation("Поле %s: допустимо %s", key, strings.Join(allowed, ", "))
	}
	return &s, nil
}

// PatchImportRow — привязка вопросов (→ binding_confirmed), решение, вид ответа, пакет, «тот же ответ».
func (s *TenderQAService) PatchImportRow(ctx context.Context, sess *QASession, sid, rowID string, raw map[string]json.RawMessage) (*repository.QAImportRow, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	var p repository.QAImportRowPatch
	if v, ok := raw["question_ids"]; ok {
		var ids []string
		if err := json.Unmarshal(v, &ids); err != nil || string(v) == "null" {
			return nil, qaValidation("Поле question_ids: ожидается массив UUID")
		}
		if len(ids) > qaMaxPatchQuestions {
			return nil, qaValidation("Поле question_ids: не больше %d вопросов", qaMaxPatchQuestions)
		}
		norm, err := qaNormalizeUUIDs("question_ids", ids)
		if err != nil {
			return nil, err
		}
		p.QuestionIDs = &norm
	}
	var err error
	if p.Decision, err = qaRawEnum(raw, "decision", "pending", "deferred", "skipped"); err != nil {
		return nil, err
	}
	if p.AnswerKind, err = qaRawEnum(raw, "answer_kind", "full", "partial"); err != nil {
		return nil, err
	}
	if p.SetPackage, p.PackageID, err = qaRawNullableUUID(raw, "package_id"); err != nil {
		return nil, err
	}
	if p.SetMerge, p.MergeIntoAnswerID, err = qaRawNullableUUID(raw, "merge_into_answer_id"); err != nil {
		return nil, err
	}
	if p.QuestionIDs == nil && p.Decision == nil && p.AnswerKind == nil && !p.SetPackage && !p.SetMerge {
		return nil, qaValidation("Нет полей для изменения")
	}
	return s.repo.PatchImportRow(ctx, sess.TenderNumber, sess.Actor.UserID, sid, rowID, p)
}

// ConfirmImportRows подтверждает выбранные строки (§7).
func (s *TenderQAService) ConfirmImportRows(ctx context.Context, sess *QASession, sid string, rowIDs []string) (*repository.QAConfirmResult, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	ids, err := qaNormalizeUUIDs("row_ids", rowIDs)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, qaValidation("Выберите строки для подтверждения")
	}
	if len(ids) > qaMaxConfirmRows {
		return nil, qaValidation("За один раз можно подтвердить не больше %d строк", qaMaxConfirmRows)
	}
	return s.repo.ConfirmImportRows(ctx, sess.TenderNumber, sess.Actor.UserID, sid, ids)
}
