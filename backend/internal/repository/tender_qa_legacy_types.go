package repository

import (
	"fmt"
	"strings"
	"time"

	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Перенос старых Google-таблиц (docs/TENDER_QA.md §3, §8): типы репозитория.

// QACodeLegacyChanged — файл при записи не совпал с файлом предпросмотра.
const QACodeLegacyChanged = "QA_LEGACY_CHANGED"

// Результат сверки записи таблицы с БД.
const (
	QALegacyNew       = "new"
	QALegacyUnchanged = "unchanged"
	QALegacyChanged   = "changed"
)

// QALegacyResp — привязка исходного имени ответственного к учётке (решает слой services).
// UserID пуст — не привязан; Review — причина сверки («Ответственный не найден: …»).
type QALegacyResp struct {
	UserID string
	Review string
}

// QALegacyClass — итог сверки одной записи: статус, что изменилось (для changed), id записи в БД.
type QALegacyClass struct {
	Status string
	What   string
	ID     string
}

// QALegacyClassification — сверка по ключам: вопросы и уточнения.
type QALegacyClassification struct {
	Questions      map[string]QALegacyClass
	Clarifications map[string]QALegacyClass
}

// QALegacyCounts — счётчики записанного (created / updated).
type QALegacyCounts struct {
	Questions      int `json:"questions"`
	Answers        int `json:"answers"`
	Packages       int `json:"packages"`
	Clarifications int `json:"clarifications"`
	Attachments    int `json:"attachments"`
}

// QALegacySkippedSheet — лист, который не записан, и причина.
type QALegacySkippedSheet struct {
	Sheet  string `json:"sheet"`
	Reason string `json:"reason"`
}

// QALegacySkippedItem — запись, изменение которой не применено, и причина.
type QALegacySkippedItem struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

// QALegacyApplyResult — фактические числа записи.
type QALegacyApplyResult struct {
	SourceID      string                 `json:"source_id"`
	Created       QALegacyCounts         `json:"created"`
	Updated       QALegacyCounts         `json:"updated"`
	Unchanged     int                    `json:"unchanged"`
	LeftForReview int                    `json:"left_for_review"`
	SkippedSheets []QALegacySkippedSheet `json:"skipped_sheets"`
	SkippedItems  []QALegacySkippedItem  `json:"skipped_items"`
}

// QALegacyApplyInput — подготовленный слоем services набор для записи.
// Result содержит только записываемые листы; Directions — направление каждого листа QA.
type QALegacyApplyInput struct {
	Result       *qaxlsx.LegacyResult
	Directions   map[string]string
	Resp         map[string]QALegacyResp // по исходному имени ответственного
	ApplyChanges bool
	SourceKind   string // legacy_qa | legacy_tz
	FileName     string
	FileSHA256   string
	FileData     []byte
	ParsedJSON   []byte
}

// resp возвращает привязку ответственного (пустая — имя не задано).
func (in *QALegacyApplyInput) resp(raw string) QALegacyResp { return legacyResp(in.Resp, raw) }

func legacyResp(m map[string]QALegacyResp, raw string) QALegacyResp {
	return m[strings.TrimSpace(raw)]
}

// legacyRespFields — (responsible_id, responsible_name) для записи: имя хранится, только если не привязано.
func legacyRespFields(r QALegacyResp, raw string) (id, name string) {
	if r.UserID != "" {
		return r.UserID, ""
	}
	return "", strings.TrimSpace(raw)
}

// legacyReview склеивает причины сверки.
func legacyReview(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "; ")
}

// legacyDate — дата для SQL (YYYY-MM-DD) или пусто: текстом, чтобы часовой пояс сессии не сдвигал день.
func legacyDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// legacyLocator — «Лист!R<строка>».
func legacyLocator(sheet string, row int) string { return fmt.Sprintf("%s!R%d", sheet, row) }

// legacyGroupKey — ключ legacy-пакета «<лист>|g<index>».
func legacyGroupKey(sheet string, index int) string { return fmt.Sprintf("%s|g%d", sheet, index) }

// legacyNorm — значение для сравнения: \r\n → \n, без краевых пробелов.
func legacyNorm(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"))
}

// legacyDiff собирает названия полей, значения которых различаются.
type legacyDiff []string

func (d *legacyDiff) cmp(label, oldV, newV string) {
	if legacyNorm(oldV) != legacyNorm(newV) {
		*d = append(*d, label)
	}
}

func (d legacyDiff) String() string {
	if len(d) == 0 {
		return "ответственный, даты или прочие поля"
	}
	return strings.Join(d, ", ")
}
