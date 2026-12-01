package repository

import "time"

// Пакеты вопросов для заказчика: типы ответов API и входные данные формирования.

// QACodePackageConflict — вопрос уже входит в живой пакет (409).
const QACodePackageConflict = "QA_PACKAGE_CONFLICT"

// Статусы пакета.
const (
	QAPackageFormed    = "formed"
	QAPackageSent      = "sent"
	QAPackageCancelled = "cancelled"
)

// QAPackageItem — строка пакета со снимком текста вопроса на момент формирования.
type QAPackageItem struct {
	QuestionID     string  `json:"question_id"`
	QuestionSeq    int     `json:"question_seq"`
	QuestionStatus string  `json:"question_status"`
	FormNo         int     `json:"form_no"`
	ExternalID     string  `json:"external_id"`
	VersionNo      int     `json:"version_no"`
	Active         bool    `json:"active"`
	TextSnapshot   string  `json:"text_snapshot"`
	RefSnapshot    *string `json:"ref_snapshot"`
	BasisSnapshot  *string `json:"basis_snapshot"`
	NoteSnapshot   *string `json:"note_snapshot"`
}

// QAPackage — пакет вопросов. Байты файла в JSON не уходят (has_file + /file).
type QAPackage struct {
	ID                 string          `json:"id"`
	TenderNumber       string          `json:"tender_number"`
	Number             int             `json:"number"`
	PublicID           string          `json:"public_id"`
	Status             string          `json:"status"`
	IsLegacy           bool            `json:"is_legacy"`
	TemplateVersion    string          `json:"template_version"`
	IncludeNotes       bool            `json:"include_notes"`
	IncludeAttachments bool            `json:"include_attachments"`
	FileName           *string         `json:"file_name"`
	FileSHA256         *string         `json:"file_sha256"`
	HasFile            bool            `json:"has_file"`
	FormedAt           time.Time       `json:"formed_at"`
	FormedBy           *string         `json:"formed_by"`
	FormedByName       *string         `json:"formed_by_name"`
	SentAt             *time.Time      `json:"sent_at"`
	SentBy             *string         `json:"sent_by"`
	SentByName         *string         `json:"sent_by_name"`
	SentDate           *string         `json:"sent_date"`
	OutgoingRef        *string         `json:"outgoing_ref"`
	CancelledAt        *time.Time      `json:"cancelled_at"`
	CancelledBy        *string         `json:"cancelled_by"`
	CancelledByName    *string         `json:"cancelled_by_name"`
	CancelReason       *string         `json:"cancel_reason"`
	RowVersion         int             `json:"row_version"`
	CreatedAt          time.Time       `json:"created_at"`
	ItemsCount         int             `json:"items_count"`
	Items              []QAPackageItem `json:"items"`
}

// QAFormAttachment — внешнее вложение вопроса для формы заказчика.
type QAFormAttachment struct {
	Name string
	Mime string
	Data []byte
}

// QAFormQuestion — вопрос в порядке формы (FormNo назначен по порядку 1..n).
type QAFormQuestion struct {
	QuestionID   string
	Seq          int
	VersionID    string
	VersionNo    int
	FormNo       int
	ExternalID   string
	Text         string
	Section      string
	DocCipher    string
	DocSheet     string
	Basis        string
	ExternalNote string
	Attachments  []QAFormAttachment
}

// QARequisites — реквизиты шапки формы: перечень, недостающее — из последней версии расчёта.
type QARequisites struct {
	Title         string
	ObjectAddress string
	ClientName    string
}

// QAPackageFormData — всё, что нужно для сборки Excel-формы пакета.
type QAPackageFormData struct {
	TenderNumber       string
	Number             int
	PublicID           string
	FormedAt           time.Time
	IncludeNotes       bool
	IncludeAttachments bool
	Requisites         QARequisites
	Questions          []QAFormQuestion
}

// QAPackageFile — готовый Excel пакета.
type QAPackageFile struct {
	Name    string
	Content []byte
}

// QAPackageFormInput — запрос на формирование пакета.
type QAPackageFormInput struct {
	QuestionIDs        []string
	IncludeNotes       bool
	IncludeAttachments bool
}

// QAPackageDownload — сохранённый файл пакета.
type QAPackageDownload struct {
	Name    string
	SHA256  string
	Content []byte
	// Open — ленивое открытие тела из S3 (Content тогда пуст).
	Open FileOpener
}

// QAFullFormQuestion — вопрос полной формы: текущая версия и текущий ответ заказчика.
type QAFullFormQuestion struct {
	QAFormQuestion
	Answer   string
	Decision string // принятое решение (decision_text вопроса)
	// SentOn — дата направления (дата письма пакета, иначе момент отправки по МСК); nil — не направлен.
	SentOn *time.Time
}

// QAFullFormData — данные полной формы для заказчика (только чтение, пакет не создаётся).
type QAFullFormData struct {
	TenderNumber string
	BuiltAt      time.Time
	Requisites   QARequisites
	Questions    []QAFullFormQuestion
}
