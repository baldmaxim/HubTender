package services

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Пакеты вопросов для заказчика (§3–§4): только координатор.

// QAPackageFormRequest — тело POST …/packages.
type QAPackageFormRequest struct {
	QuestionIDs        []string `json:"question_ids"`
	IncludeNotes       bool     `json:"include_notes"`
	IncludeAttachments bool     `json:"include_attachments"`
}

// QAPackageSendRequest — тело POST …/packages/{pid}/send.
type QAPackageSendRequest struct {
	RowVersion  *int    `json:"row_version"`
	SentDate    *string `json:"sent_date"`
	OutgoingRef *string `json:"outgoing_ref"`
}

// QAPackageCancelRequest — тело POST …/packages/{pid}/cancel.
type QAPackageCancelRequest struct {
	RowVersion *int   `json:"row_version"`
	Reason     string `json:"reason"`
}

// qaMSK — часовой пояс компании: дата пакета в форме и даты без зоны.
var qaMSK = time.FixedZone("MSK", 3*60*60)

func (s *TenderQAService) ListPackages(ctx context.Context, sess *QASession) ([]repository.QAPackage, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	return s.repo.ListPackages(ctx, sess.TenderNumber)
}

func (s *TenderQAService) PackageCandidates(ctx context.Context, sess *QASession) ([]repository.QAQuestionItem, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	return s.repo.PackageCandidates(ctx, sess.TenderNumber)
}

func (s *TenderQAService) GetPackage(ctx context.Context, sess *QASession, id string) (*repository.QAPackage, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	p, err := s.repo.GetPackage(ctx, sess.TenderNumber, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Пакет не найден")
	}
	return p, nil
}

// qaNormalizeUUIDs: нижний регистр, проверка формата, без повторов, порядок сохраняется.
func qaNormalizeUUIDs(field string, ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.ToLower(strings.TrimSpace(id))
		if !repository.IsQAUUID(id) {
			return nil, qaValidation("Поле %s: ожидаются UUID", field)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// FormPackage формирует пакет и хранит Excel-форму в БД.
func (s *TenderQAService) FormPackage(ctx context.Context, sess *QASession, req QAPackageFormRequest) (*repository.QAPackage, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	ids, err := qaNormalizeUUIDs("question_ids", req.QuestionIDs)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, qaValidation("Выберите хотя бы один вопрос")
	}
	return s.repo.FormPackage(ctx, sess.TenderNumber, sess.Actor.UserID, repository.QAPackageFormInput{
		QuestionIDs: ids, IncludeNotes: req.IncludeNotes, IncludeAttachments: req.IncludeAttachments,
	}, qaBuildPackageFile)
}

// qaFileNameReplacer убирает из имени файла символы, недопустимые в файловых системах.
var qaFileNameReplacer = strings.NewReplacer("/", "_", `\`, "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_")

// qaBuildPackageFile собирает xlsx формы (template base-v1) и имя «<номер> Вопросы пакет <N>.xlsx».
func qaBuildPackageFile(d repository.QAPackageFormData) (repository.QAPackageFile, error) {
	in := qaxlsx.FormInput{
		Title: d.Requisites.Title, ObjectAddress: d.Requisites.ObjectAddress, ClientName: d.Requisites.ClientName,
		TenderNumber: d.TenderNumber, PackageNumber: d.Number, PackageDate: d.FormedAt.In(qaMSK),
		PackagePublicID: d.PublicID, IncludeNotes: d.IncludeNotes,
	}
	for _, q := range d.Questions {
		row := qaxlsx.FormRow{
			FormNo: q.FormNo, ExternalID: q.ExternalID, Text: q.Text, Basis: q.Basis,
			Ref: qaFormRef(q),
		}
		if d.IncludeNotes {
			row.Note = q.ExternalNote
		}
		for _, a := range q.Attachments {
			row.Images = append(row.Images, qaxlsx.FormImage{Name: a.Name, Data: a.Data, Ext: qaImageExt(a.Mime)})
		}
		in.Rows = append(in.Rows, row)
	}
	content, err := qaxlsx.BuildCustomerForm(in)
	if err != nil {
		return repository.QAPackageFile{}, err
	}
	return repository.QAPackageFile{Name: qaFileNumber(d.TenderNumber) + " Вопросы пакет " + strconv.Itoa(d.Number) + ".xlsx", Content: content}, nil
}

// qaFileNumber — номер тендера, пригодный для имени файла.
func qaFileNumber(tenderNumber string) string {
	num := strings.TrimSpace(qaFileNameReplacer.Replace(tenderNumber))
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, num)
}

// qaFormRef — «раздел, шифр, лист» строки формы.
func qaFormRef(q repository.QAFormQuestion) string {
	return strings.Join(qaNonEmpty(q.Section, q.DocCipher, q.DocSheet), ", ")
}

// QAFullFormFile — готовая полная форма для заказчика.
type QAFullFormFile struct {
	Name    string
	Content []byte
}

// FullForm собирает полную форму «все вопросы и ответы» в шаблоне пакета (base-v1): исходящие вопросы
// тендера кроме снятых, по seq; колонка «Ответ заказчика» — текущий ответ. Только чтение, доступно участнику.
// Внутренние поля (решение СУ-10, внутренняя заметка) и внутренние вложения в форму не попадают.
func (s *TenderQAService) FullForm(ctx context.Context, sess *QASession) (*QAFullFormFile, error) {
	d, err := s.repo.FullFormData(ctx, sess.TenderNumber)
	if err != nil {
		return nil, err
	}
	in := qaxlsx.FormInput{
		Title: d.Requisites.Title, ObjectAddress: d.Requisites.ObjectAddress, ClientName: d.Requisites.ClientName,
		TenderNumber: d.TenderNumber, PackageDate: d.BuiltAt.In(qaMSK), IncludeNotes: true,
	}
	for _, q := range d.Questions {
		row := qaxlsx.FormRow{
			FormNo: q.FormNo, ExternalID: q.ExternalID, Text: q.Text, Basis: q.Basis, Ref: qaFormRef(q.QAFormQuestion),
			Note: q.ExternalNote, Answer: q.Answer,
		}
		for _, a := range q.Attachments {
			row.Images = append(row.Images, qaxlsx.FormImage{Name: a.Name, Data: a.Data, Ext: qaImageExt(a.Mime)})
		}
		in.Rows = append(in.Rows, row)
	}
	content, err := qaxlsx.BuildCustomerForm(in)
	if err != nil {
		return nil, err
	}
	return &QAFullFormFile{Name: qaFileNumber(d.TenderNumber) + " Вопросы и ответы.xlsx", Content: content}, nil
}

func qaNonEmpty(parts ...string) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// qaImageExt — расширение для qaxlsx.FormImage: png/jpeg вставляются картинкой, прочее уходит в «Вложение: …».
func qaImageExt(mime string) string {
	switch mime {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpeg"
	}
	return "bin"
}

func parseQASentDate(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*raw))
	if err != nil {
		return nil, qaValidation("Поле sent_date: ожидается дата ГГГГ-ММ-ДД")
	}
	return &t, nil
}

// SendPackage отмечает пакет отправленным; не отправленные вопросы (draft/review/ready) → sent.
func (s *TenderQAService) SendPackage(ctx context.Context, sess *QASession, id string, req QAPackageSendRequest) (*repository.QAPackage, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	if req.RowVersion == nil {
		return nil, qaValidation("Поле row_version обязательно")
	}
	date, err := parseQASentDate(req.SentDate)
	if err != nil {
		return nil, err
	}
	ref := ""
	if req.OutgoingRef != nil {
		ref = QACleanText(*req.OutgoingRef)
	}
	if len([]rune(ref)) > qaMaxShort {
		return nil, qaValidation("Поле outgoing_ref: не больше %d символов", qaMaxShort)
	}
	return s.repo.SendPackage(ctx, sess.TenderNumber, id, sess.Actor.UserID, *req.RowVersion, date, ref)
}

// CancelPackage отменяет сформированный пакет (причина обязательна).
func (s *TenderQAService) CancelPackage(ctx context.Context, sess *QASession, id string, req QAPackageCancelRequest) (*repository.QAPackage, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	if req.RowVersion == nil {
		return nil, qaValidation("Поле row_version обязательно")
	}
	reason := QACleanText(req.Reason)
	if reason == "" {
		return nil, qaValidation("Укажите причину отмены пакета")
	}
	if len([]rune(reason)) > qaMaxNote {
		return nil, qaValidation("Причина: не больше %d символов", qaMaxNote)
	}
	return s.repo.CancelPackage(ctx, sess.TenderNumber, id, sess.Actor.UserID, *req.RowVersion, reason)
}

// PackageFile отдаёт сохранённый Excel пакета (те же байты, что при формировании).
func (s *TenderQAService) PackageFile(ctx context.Context, sess *QASession, id string) (*repository.QAPackageDownload, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	d, err := s.repo.PackageFile(ctx, sess.TenderNumber, id, sess.Actor.UserID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Файл пакета не найден")
	}
	return d, nil
}
