package repository

import (
	"encoding/json"
	"time"
)

// «Вопросы и уточнения» по тендеру: типы ответов API и ошибки домена.
// Записи привязаны к тендеру без версии — по tender_number (btrim).

// Коды ошибок домена. HTTP-статус по коду определяет слой handlers.
const (
	QACodeForbidden          = "QA_FORBIDDEN"
	QACodeNotFound           = "QA_NOT_FOUND"
	QACodeNoTenderNumber     = "QA_NO_TENDER_NUMBER"
	QACodeConflict           = "QA_CONFLICT"
	QACodeLockedInPackage    = "QA_LOCKED_IN_PACKAGE"
	QACodeInvalidState       = "QA_INVALID_STATE"
	QACodeCloseNeedsDecision = "QA_CLOSE_NEEDS_DECISION"
	QACodeValidation         = "QA_VALIDATION"
	QACodeTooLarge           = "QA_TOO_LARGE"
	QACodeBadRequest         = "QA_BAD_REQUEST"
)

// QAError — ожидаемая ошибка домена (не 500). Current заполняется для
// QA_CONFLICT: актуальная запись в том же виде, что отдаёт GET.
type QAError struct {
	Code    string
	Message string
	Current any
}

func (e *QAError) Error() string { return e.Code + ": " + e.Message }

// NewQAError создаёт ошибку домена.
func NewQAError(code, message string) *QAError { return &QAError{Code: code, Message: message} }

// Направления и статусы вопроса.
const (
	QADirectionOutgoing = "outgoing"
	QADirectionIncoming = "incoming"

	QAStatusDraft     = "draft"
	QAStatusReview    = "review"
	QAStatusReady     = "ready"
	QAStatusSent      = "sent"
	QAStatusPartial   = "partial"
	QAStatusAnswered  = "answered"
	QAStatusClosed    = "closed"
	QAStatusWithdrawn = "withdrawn"
)

// QAUnsentStatuses — статусы «не отправленного» исходящего вопроса: такие вопросы
// — кандидаты пакета, допустимы при формировании, а при отправке пакета → sent.
// Единственный источник для кандидатов, проверки формирования и SendPackage.
var QAUnsentStatuses = []string{QAStatusDraft, QAStatusReview, QAStatusReady}

// IsQAUnsentStatus — статус входит в QAUnsentStatuses.
func IsQAUnsentStatus(status string) bool {
	for _, s := range QAUnsentStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// QAEditableStatuses — статусы вопроса без ответа: внешние поля (текст, вложения)
// автор или координатор правят прямо, в том числе после отправки заказчику (sent).
var QAEditableStatuses = []string{QAStatusDraft, QAStatusReview, QAStatusReady, QAStatusSent}

// IsQAEditableStatus — статус входит в QAEditableStatuses.
func IsQAEditableStatus(status string) bool {
	for _, s := range QAEditableStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// QAClientPosition — позиция заказчика, к которой привязан вопрос.
type QAClientPosition struct {
	ID             string  `json:"id"`
	PositionNumber float64 `json:"position_number"`
	WorkName       string  `json:"work_name"`
}

// QAQuestion — вопрос с текстом текущей версии. Один и тот же вид отдают список,
// карточка, создание, правка и тело `current` ошибки QA_CONFLICT.
type QAQuestion struct {
	ID               string            `json:"id"`
	TenderNumber     string            `json:"tender_number"`
	Seq              int               `json:"seq"`
	Direction        string            `json:"direction"`
	Status           string            `json:"status"`
	CurrentVersion   int               `json:"current_version"`
	AuthorID         *string           `json:"author_id"`
	AuthorName       *string           `json:"author_name"`
	ResponsibleID    *string           `json:"responsible_id"`
	ResponsibleName  *string           `json:"responsible_name"`
	Text             string            `json:"text"`
	Section          *string           `json:"section"`
	DocCipher        *string           `json:"doc_cipher"`
	DocSheet         *string           `json:"doc_sheet"`
	Basis            *string           `json:"basis"`
	DocLink          *string           `json:"doc_link"`
	ExternalNote     *string           `json:"external_note"`
	InternalNote     *string           `json:"internal_note"`
	ParentQuestionID *string           `json:"parent_question_id"`
	ClientPositionID *string           `json:"client_position_id"`
	ClientPosition   *QAClientPosition `json:"client_position"`
	DecisionText     *string           `json:"decision_text"`
	DecisionBy       *string           `json:"decision_by"`
	DecisionByName   *string           `json:"decision_by_name"`
	DecisionAt       *time.Time        `json:"decision_at"`
	Acknowledged     bool              `json:"acknowledged"`
	AccountedInCalc  bool              `json:"accounted_in_calc"`
	AccountedAt      *time.Time        `json:"accounted_at"`
	AccountedBy      *string           `json:"accounted_by"`
	AccountedNote    *string           `json:"accounted_note"`
	ReturnReason     *string           `json:"return_reason"`
	WithdrawReason   *string           `json:"withdraw_reason"`
	ClosedAt         *time.Time        `json:"closed_at"`
	ClosedBy         *string           `json:"closed_by"`
	IsLegacy         bool              `json:"is_legacy"`
	LegacyNumber     *string           `json:"legacy_number"`
	LegacySheet      *string           `json:"legacy_sheet"`
	NeedsReview      *string           `json:"needs_review"`
	RowVersion       int               `json:"row_version"`
	CreatedAt        time.Time         `json:"created_at"`
	CreatedBy        *string           `json:"created_by"`
	UpdatedAt        time.Time         `json:"updated_at"`
	UpdatedBy        *string           `json:"updated_by"`
}

// QALastAnswer — последний подтверждённый ответ по вопросу.
type QALastAnswer struct {
	ID          string     `json:"id"`
	Text        string     `json:"text"`
	Kind        string     `json:"kind"`
	VersionNo   int        `json:"version_no"`
	AnswerDate  *string    `json:"answer_date"`
	ReceivedAt  *time.Time `json:"received_at"`
	ConfirmedAt time.Time  `json:"confirmed_at"`
}

// QAPackageRef — краткая ссылка вопроса на пакет.
type QAPackageRef struct {
	ID       string  `json:"id"`
	Number   int     `json:"number"`
	Status   string  `json:"status"`
	FormNo   int     `json:"form_no"`
	SentDate *string `json:"sent_date"`
}

// QAQuestionItem — строка списка вопросов (и ответ создания/правки/действий).
type QAQuestionItem struct {
	QAQuestion
	LastAnswer       *QALastAnswer  `json:"last_answer"`
	Packages         []QAPackageRef `json:"packages"`
	AttachmentsCount int            `json:"attachments_count"`
	// SentDate — самая ранняя дата отправки среди пакетов со статусом sent (YYYY-MM-DD).
	SentDate *string `json:"sent_date"`
	// AnswerDate — дата последнего ответа: answer_date, иначе дата подтверждения (МСК).
	AnswerDate *string `json:"answer_date"`
}

// QAQuestionVersion — версия текста вопроса.
type QAQuestionVersion struct {
	ID            string    `json:"id"`
	VersionNo     int       `json:"version_no"`
	Text          string    `json:"text"`
	Section       *string   `json:"section"`
	DocCipher     *string   `json:"doc_cipher"`
	DocSheet      *string   `json:"doc_sheet"`
	Basis         *string   `json:"basis"`
	ExternalNote  *string   `json:"external_note"`
	CreatedAt     time.Time `json:"created_at"`
	CreatedBy     *string   `json:"created_by"`
	CreatedByName *string   `json:"created_by_name"`
}

// QAAnswerSource — источник ответа (файл, письмо, фрагмент).
type QAAnswerSource struct {
	SourceID  string     `json:"source_id"`
	Kind      string     `json:"kind"`
	FileName  *string    `json:"file_name"`
	Sheet     *string    `json:"sheet"`
	Locator   string     `json:"locator"`
	EmailFrom *string    `json:"email_from"`
	EmailDate *time.Time `json:"email_date"`
	EmailLink *string    `json:"email_link"`
	Fragment  *string    `json:"fragment"`
}

// QAAnswer — подтверждённый ответ заказчика по вопросу.
type QAAnswer struct {
	ID               string             `json:"id"`
	Text             string             `json:"text"`
	Kind             string             `json:"kind"`
	VersionNo        int                `json:"version_no"`
	SupersedesAnswer *string            `json:"supersedes_answer_id"`
	AnswerDate       *string            `json:"answer_date"`
	ReceivedAt       *time.Time         `json:"received_at"`
	ConfirmedAt      time.Time          `json:"confirmed_at"`
	ConfirmedBy      *string            `json:"confirmed_by"`
	ConfirmedByName  *string            `json:"confirmed_by_name"`
	PackageID        *string            `json:"package_id"`
	Sources          []QAAnswerSource   `json:"sources"`
	Attachments      []QAAttachmentMeta `json:"attachments"`
}

// QAPackageItemSnapshot — строка пакета со снимком текста.
type QAPackageItemSnapshot struct {
	FormNo        int     `json:"form_no"`
	ExternalID    string  `json:"external_id"`
	VersionNo     int     `json:"version_no"`
	Active        bool    `json:"active"`
	TextSnapshot  string  `json:"text_snapshot"`
	RefSnapshot   *string `json:"ref_snapshot"`
	BasisSnapshot *string `json:"basis_snapshot"`
	NoteSnapshot  *string `json:"note_snapshot"`
}

// QAQuestionPackage — пакет, в который входил вопрос.
type QAQuestionPackage struct {
	ID          string                  `json:"id"`
	Number      int                     `json:"number"`
	PublicID    string                  `json:"public_id"`
	Status      string                  `json:"status"`
	SentDate    *string                 `json:"sent_date"`
	OutgoingRef *string                 `json:"outgoing_ref"`
	FormedAt    time.Time               `json:"formed_at"`
	Items       []QAPackageItemSnapshot `json:"items"`
}

// QAQuestionClarification — уточнение, связанное с вопросом.
type QAQuestionClarification struct {
	ID         string  `json:"id"`
	Seq        int     `json:"seq"`
	Kind       string  `json:"kind"`
	Section    string  `json:"section"`
	Appendix   *string `json:"appendix"`
	Clause     *string `json:"clause"`
	ExecStatus string  `json:"exec_status"`
	AnswerID   *string `json:"answer_id"`
}

// QAAuditEntry — запись журнала.
type QAAuditEntry struct {
	ID       int64           `json:"id"`
	Action   string          `json:"action"`
	UserID   *string         `json:"user_id"`
	UserName *string         `json:"user_name"`
	At       time.Time       `json:"at"`
	Details  json.RawMessage `json:"details"`
}

// QAQuestionCard — карточка вопроса. Поля вопроса и last_answer/attachments_count
// те же, что в списке; packages здесь подробные (со снимками строк).
type QAQuestionCard struct {
	QAQuestion
	LastAnswer       *QALastAnswer             `json:"last_answer"`
	SentDate         *string                   `json:"sent_date"`
	AnswerDate       *string                   `json:"answer_date"`
	AttachmentsCount int                       `json:"attachments_count"`
	Versions         []QAQuestionVersion       `json:"versions"`
	Answers          []QAAnswer                `json:"answers"`
	Packages         []QAQuestionPackage       `json:"packages"`
	Clarifications   []QAQuestionClarification `json:"clarifications"`
	Attachments      []QAAttachmentMeta        `json:"attachments"`
	Audit            []QAAuditEntry            `json:"audit"`
}

// QAAttachmentMeta — вложение без байтов.
type QAAttachmentMeta struct {
	ID            string    `json:"id"`
	OwnerType     string    `json:"owner_type"`
	OwnerID       string    `json:"owner_id"`
	FileName      string    `json:"file_name"`
	Mime          string    `json:"mime"`
	SizeBytes     int       `json:"size_bytes"`
	IsExternal    bool      `json:"is_external"`
	Origin        *string   `json:"origin"`
	Inline        bool      `json:"inline"`
	CreatedAt     time.Time `json:"created_at"`
	CreatedBy     *string   `json:"created_by"`
	CreatedByName *string   `json:"created_by_name"`
}

// QAAttachmentFile — вложение с байтами для скачивания.
type QAAttachmentFile struct {
	QAAttachmentMeta
	SHA256  string `json:"-"`
	Content []byte `json:"-"`
	// Open — ленивое открытие тела из S3 (Content тогда пуст).
	Open FileOpener `json:"-"`
}

// QAClarificationLink — связь уточнения с вопросом.
type QAClarificationLink struct {
	ID          string  `json:"id"`
	QuestionID  string  `json:"question_id"`
	QuestionSeq int     `json:"question_seq"`
	AnswerID    *string `json:"answer_id"`
}

// QAClarification — уточнение по ТЗ или проверка расчёта.
type QAClarification struct {
	ID              string                `json:"id"`
	TenderNumber    string                `json:"tender_number"`
	Seq             int                   `json:"seq"`
	Kind            string                `json:"kind"`
	Section         string                `json:"section"`
	Appendix        *string               `json:"appendix"`
	Clause          *string               `json:"clause"`
	OriginalText    *string               `json:"original_text"`
	ProposedText    *string               `json:"proposed_text"`
	Rationale       *string               `json:"rationale"`
	RequiredText    *string               `json:"required_text"`
	DocumentRef     *string               `json:"document_ref"`
	ResponsibleID   *string               `json:"responsible_id"`
	ResponsibleName *string               `json:"responsible_name"`
	ExecStatus      string                `json:"exec_status"`
	Note            *string               `json:"note"`
	PricingNote     *string               `json:"pricing_note"`
	Legend          *string               `json:"legend"`
	IsLegacy        bool                  `json:"is_legacy"`
	LegacyNumber    *string               `json:"legacy_number"`
	LegacySheet     *string               `json:"legacy_sheet"`
	NeedsReview     *string               `json:"needs_review"`
	RowVersion      int                   `json:"row_version"`
	CreatedAt       time.Time             `json:"created_at"`
	CreatedBy       *string               `json:"created_by"`
	UpdatedAt       time.Time             `json:"updated_at"`
	UpdatedBy       *string               `json:"updated_by"`
	Links           []QAClarificationLink `json:"links"`
}

// QAAnchor — привязка строки перечня к номеру тендера. Расчётный тендер не
// обязателен: HasCalcTender=false, CalcTenderID=nil — записи перечня без расчёта.
type QAAnchor struct {
	TenderNumber  string  `json:"tender_number"`
	Title         string  `json:"title"`
	ClientName    string  `json:"client_name"`
	ObjectAddress *string `json:"object_address"`
	HasCalcTender bool    `json:"has_calc_tender"`
	CalcTenderID  *string `json:"calc_tender_id"`
}

// QAUser — пользователь для выбора ответственного.
type QAUser struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
}

// QAPosition — позиция заказчика для выбора в вопросе.
type QAPosition struct {
	ID             string  `json:"id"`
	PositionNumber float64 `json:"position_number"`
	WorkName       string  `json:"work_name"`
}

// QAQuestionFilter — фильтры списка вопросов (пустое поле — без фильтра).
type QAQuestionFilter struct {
	Statuses      []string
	Section       string
	ResponsibleID string
	PackageID     string
	Direction     string
	Query         string
}
