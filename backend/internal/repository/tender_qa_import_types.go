package repository

import (
	"encoding/json"
	"time"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

// Импорт ответов заказчика: источники (xlsx, письмо), строки предпросмотра, подтверждение.

// QAImagePlaceholder — текст ответа для строки, в которой есть только изображение.
const QAImagePlaceholder = "(см. изображение)"

// Виды источников ответов.
const (
	QASourceXlsx  = "xlsx"
	QASourceEmail = "email"
)

// QASource — источник ответов без байтов файла (file_content в JSON не уходит).
type QASource struct {
	ID             string          `json:"id"`
	TenderNumber   string          `json:"tender_number"`
	Kind           string          `json:"kind"`
	Status         string          `json:"status"`
	FileName       *string         `json:"file_name"`
	FileSHA256     *string         `json:"file_sha256"`
	SheetName      *string         `json:"sheet_name"`
	HeaderRow      *int            `json:"header_row"`
	ColumnMap      json.RawMessage `json:"column_map"`
	PackageID      *string         `json:"package_id"`
	PackageNumber  *int            `json:"package_number"`
	EmailFrom      *string         `json:"email_from"`
	EmailSubject   *string         `json:"email_subject"`
	EmailDate      *time.Time      `json:"email_date"`
	ReceivedAt     *time.Time      `json:"received_at"`
	EmailMessageID *string         `json:"email_message_id"`
	EmailLink      *string         `json:"email_link"`
	EmailText      *string         `json:"email_text"`
	RowVersion     int             `json:"row_version"`
	CreatedAt      time.Time       `json:"created_at"`
	CreatedBy      *string         `json:"created_by"`
	CreatedByName  *string         `json:"created_by_name"`
	RowsTotal      int             `json:"rows_total"`
	RowsPending    int             `json:"rows_pending"`
	RowsConfirmed  int             `json:"rows_confirmed"`
}

// QAImportCandidate — кандидат-вопрос строки импорта; text — первые 200 символов текущей версии.
type QAImportCandidate struct {
	QuestionID string  `json:"question_id"`
	Seq        int     `json:"seq"`
	Score      float64 `json:"score"`
	Reason     string  `json:"reason"`
	Text       string  `json:"text"`
}

// QAImportRow — строка предпросмотра.
type QAImportRow struct {
	ID                  string              `json:"id"`
	SourceID            string              `json:"source_id"`
	Locator             string              `json:"locator"`
	Raw                 json.RawMessage     `json:"raw"`
	FormNo              *int                `json:"form_no"`
	ExternalID          *string             `json:"external_id"`
	QuestionText        *string             `json:"question_text"`
	RefText             *string             `json:"ref_text"`
	AnswerText          *string             `json:"answer_text"`
	PackageID           *string             `json:"package_id"`
	PackageNumber       *int                `json:"package_number"`
	ProposedQuestionIDs []string            `json:"proposed_question_ids"`
	Candidates          []QAImportCandidate `json:"candidates"`
	MatchResult         *string             `json:"match_result"`
	MatchReason         *string             `json:"match_reason"`
	Decision            string              `json:"decision"`
	AnswerKind          string              `json:"answer_kind"`
	BindingConfirmed    bool                `json:"binding_confirmed"`
	MergeIntoAnswerID   *string             `json:"merge_into_answer_id"`
	ConfirmedAnswerID   *string             `json:"confirmed_answer_id"`
	UpdatedAt           time.Time           `json:"updated_at"`
	Images              []QAAttachmentMeta  `json:"images"`
}

// QAImportDetail — источник со строками.
type QAImportDetail struct {
	Source QASource      `json:"source"`
	Rows   []QAImportRow `json:"rows"`
}

// QASourceInput — данные нового источника (повтор по content_sha256 возвращает прежний).
type QASourceInput struct {
	Kind           string
	ContentSHA256  string
	FileName       string
	FileContent    []byte
	EmailFrom      string
	EmailSubject   string
	EmailDate      *time.Time
	ReceivedAt     *time.Time
	EmailMessageID string
	EmailLink      string
	EmailText      string
}

// QASourceState — источник вместе с байтами файла для (пере)разбора.
type QASourceState struct {
	ID          string
	Kind        string
	Status      string
	FileName    string
	FileContent []byte
	EmailText   string
	PackageID   string
}

// QAMatchPackage — пакет тендера для распознавания по public_id.
type QAMatchPackage struct {
	ID       string
	Number   int
	PublicID string
	Status   string
}

// QAMatchContext — данные ТОЛЬКО этого тендера для qamatch.Match.
type QAMatchContext struct {
	Packages  []QAMatchPackage
	Items     []qamatch.PackageItem
	Questions []qamatch.Question
	Answers   []qamatch.ConfirmedAnswer // последний подтверждённый ответ каждого вопроса
}

// QAImportImage — картинка строки (сохраняется как attachment owner_type='import_row').
type QAImportImage struct {
	FileName string
	Mime     string
	SHA256   string
	Content  []byte
	Origin   string
}

// QAImportRowDraft — готовая к записи строка предпросмотра.
type QAImportRowDraft struct {
	Locator      string
	Raw          []byte
	FormNo       *int
	ExternalID   string
	QuestionText string
	RefText      string
	AnswerText   string
	PackageID    string
	Proposed     []string
	Candidates   []QAImportCandidate
	Result       string
	Reason       string
	Binding      bool
	Images       []QAImportImage
}

// QAParseResult — результат разбора: распознанный пакет и строки.
type QAParseResult struct {
	PackageID string
	Rows      []QAImportRowDraft
}

// QAParseSourceUpdate — параметры разбора, сохраняемые в источнике (xlsx).
type QAParseSourceUpdate struct {
	SheetName *string
	HeaderRow *int
	ColumnMap []byte
}

// QAImportRowPatch — правка строки координатором; Set* — признак «поле передано».
type QAImportRowPatch struct {
	QuestionIDs       *[]string
	Decision          *string
	AnswerKind        *string
	SetPackage        bool
	PackageID         string
	SetMerge          bool
	MergeIntoAnswerID string
}

// QAConfirmSkip — строка, не взятая при подтверждении.
type QAConfirmSkip struct {
	RowID  string `json:"row_id"`
	Reason string `json:"reason"`
}

// QAConfirmResult — итог подтверждения: created — новые ответы, merged — строки, присоединённые
// к существующему ответу, versions — вопросы, у которых появилась версия ответа №2+, skipped — не взятые строки.
type QAConfirmResult struct {
	Created     int             `json:"created"`
	Merged      int             `json:"merged"`
	Versions    int             `json:"versions"`
	Skipped     int             `json:"skipped"`
	SkippedRows []QAConfirmSkip `json:"skipped_rows"`
}
