package qaxlsx

import "time"

// Типы листов выгрузки Google Sheets (docs/TENDER_QA.md §8).
const (
	SheetQA        = "qa"
	SheetTZEdit    = "tz_edit"
	SheetSTU       = "stu"
	SheetCalcCheck = "calc_check"
	SheetUnknown   = "unknown"
)

// Направление вопросов листа.
const (
	DirOutgoing = "outgoing"
	DirIncoming = "incoming"
)

// Виды уточнений.
const (
	KindTZEdit    = "tz_edit"
	KindCalcCheck = "calc_check"
)

// Статусы исполнения уточнения.
const (
	ExecOpen       = "open"
	ExecInProgress = "in_progress"
	ExecDone       = "done"
	ExecNotNeeded  = "not_needed"
)

// LegacyGroup — групповая строка «Направлено dd.mm.yyyy» / «Будет направлено».
// Index считается с 1 в пределах листа; Row — номер строки (1-based).
type LegacyGroup struct {
	Index    int
	Sent     bool
	SentDate *time.Time
	Label    string
	Row      int
}

// LegacySheet — отчёт по листу. HeaderRow 1-based, 0 — шапка не найдена.
// Direction пуст при DirectionRequired (направление выбирает координатор).
type LegacySheet struct {
	Name                string
	Kind                string
	HeaderRow           int
	Direction           string
	DirectionRequired   bool
	Groups              []LegacyGroup
	Questions           int // записей вопросов
	Answers             int // из них с ответом
	Clarifications      int
	SkippedTemplateRows int // строки, где заполнен только №
	ContinuationRows    int // строки-продолжения, присоединённые к предыдущей записи
}

// LegacyQuestion — вопрос из листа QA. Number — как в таблице (может быть пустым).
// GroupIndex — индекс группы (0 — на листе нет групповых строк).
type LegacyQuestion struct {
	Key            string
	Hash           string
	Sheet          string
	Row            int
	Number         string
	GroupIndex     int
	Responsible    string
	Date           *time.Time
	AnswerDate     *time.Time
	Ref            string
	Basis          string
	Text           string
	Answer         string
	Decision       string
	Acknowledged   bool
	NeedsReview    string
	QuestionImages []RowImage
	AnswerImages   []RowImage
}

// LegacyClarification — запись уточнения (tz_edit, СТУ/ТУ, calc_check).
type LegacyClarification struct {
	Key          string
	Hash         string
	Sheet        string
	Row          int
	Number       string
	Kind         string
	Section      string
	Appendix     string
	OriginalText string
	ProposedText string
	Rationale    string
	RequiredText string
	DocumentRef  string
	Responsible  string
	ExecStatus   string
	Note         string
	PricingNote  string
	Legend       string
	NeedsReview  string
}

// Disputed — спорная строка: нужна сверка координатором или строка не перенесена.
type Disputed struct {
	Sheet  string
	Row    int
	Reason string
}

// LegacyResult — результат разбора выгрузки.
type LegacyResult struct {
	Sheets         []LegacySheet
	Questions      []LegacyQuestion
	Clarifications []LegacyClarification
	Disputed       []Disputed
}
