package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Перенос старых Google-таблиц (§3, §8): только координатор. Preview ничего не пишет;
// apply пишет одной транзакцией по тому же разбору и той же сверке.

// QALegacyOptions — поле options запроса apply.
type QALegacyOptions struct {
	ExpectedSHA256 string            `json:"expected_sha256"`
	ApplyChanges   bool              `json:"apply_changes"`
	SheetDirection map[string]string `json:"sheet_direction"`
}

// QALegacyGroupOut — группа «Направлено / Будет направлено» листа.
type QALegacyGroupOut struct {
	Index    int     `json:"index"`
	Sent     bool    `json:"sent"`
	SentDate *string `json:"sent_date"`
	Label    string  `json:"label"`
	Row      int     `json:"row"`
}

// QALegacySheetOut — отчёт preview по листу.
type QALegacySheetOut struct {
	Sheet               string             `json:"sheet"`
	Kind                string             `json:"kind"`
	Direction           string             `json:"direction"`
	DirectionRequired   bool               `json:"direction_required"`
	HeaderRow           int                `json:"header_row"`
	Questions           int                `json:"questions"`
	Answers             int                `json:"answers"`
	Decisions           int                `json:"decisions"`
	Clarifications      int                `json:"clarifications"`
	SkippedTemplateRows int                `json:"skipped_template_rows"`
	ContinuationRows    int                `json:"continuation_rows"`
	Groups              []QALegacyGroupOut `json:"groups"`
	New                 int                `json:"new"`
	Unchanged           int                `json:"unchanged"`
	Changed             int                `json:"changed"`
}

// QALegacyDisputedOut — спорная строка.
type QALegacyDisputedOut struct {
	Sheet  string `json:"sheet"`
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}

// QALegacyChangedItem — запись, изменившаяся в таблице с прошлого переноса.
type QALegacyChangedItem struct {
	Key   string `json:"key"`
	Sheet string `json:"sheet"`
	Row   int    `json:"row"`
	What  string `json:"what"`
}

// QALegacyTotals — итоги по файлу.
type QALegacyTotals struct {
	Questions           int `json:"questions"`
	Answers             int `json:"answers"`
	Decisions           int `json:"decisions"`
	Clarifications      int `json:"clarifications"`
	SkippedTemplateRows int `json:"skipped_template_rows"`
	ContinuationRows    int `json:"continuation_rows"`
	Disputed            int `json:"disputed"`
	New                 int `json:"new"`
	Unchanged           int `json:"unchanged"`
	Changed             int `json:"changed"`
}

// QALegacyPreview — ответ POST …/legacy/preview.
type QALegacyPreview struct {
	FileSHA256   string                `json:"file_sha256"`
	Kind         string                `json:"kind"` // legacy_qa | legacy_tz | mixed
	Sheets       []QALegacySheetOut    `json:"sheets"`
	Disputed     []QALegacyDisputedOut `json:"disputed"`
	ChangedItems []QALegacyChangedItem `json:"changed_items"`
	Totals       QALegacyTotals        `json:"totals"`
}

// qaLegacyParsed — разбор файла и привязка ответственных (общие для preview и apply).
type qaLegacyParsed struct {
	sha  string
	kind string
	res  *qaxlsx.LegacyResult
	resp map[string]repository.QALegacyResp
}

func (s *TenderQAService) legacyParse(ctx context.Context, sess *QASession, data []byte) (*qaLegacyParsed, error) {
	if len(data) == 0 {
		return nil, qaValidation("Файл пустой")
	}
	if len(data) > QAMaxAttachmentBytes {
		return nil, repository.NewQAError(repository.QACodeTooLarge, "Файл больше 15 МБ")
	}
	res, err := qaxlsx.ParseLegacy(data)
	if err != nil {
		return nil, qaWorkbookErr(err)
	}
	var hasQA, hasTZ bool
	for _, sh := range res.Sheets {
		switch sh.Kind {
		case qaxlsx.SheetQA:
			hasQA = true
		case qaxlsx.SheetTZEdit, qaxlsx.SheetSTU, qaxlsx.SheetCalcCheck:
			hasTZ = true
		}
	}
	p := &qaLegacyParsed{sha: qaSHA256Hex(data), res: res}
	switch {
	case hasQA && hasTZ:
		p.kind = "mixed"
	case hasQA:
		p.kind = "legacy_qa"
	case hasTZ:
		p.kind = "legacy_tz"
	default:
		return nil, qaValidation("В файле не распознаны листы вопросов или уточнений по ТЗ")
	}

	users, err := s.repo.LegacyCandidateUsers(ctx)
	if err != nil {
		return nil, err
	}
	p.resp = map[string]repository.QALegacyResp{}
	resolve := func(raw string) {
		raw = strings.TrimSpace(raw)
		if _, done := p.resp[raw]; raw == "" || done {
			return
		}
		id, review := QAMatchResponsible(raw, users)
		p.resp[raw] = repository.QALegacyResp{UserID: id, Review: review}
	}
	for _, q := range res.Questions {
		resolve(q.Responsible)
	}
	for _, c := range res.Clarifications {
		resolve(c.Responsible)
	}
	return p, nil
}

// sourceKind — вид источника: «mixed» хранится как legacy_qa (CHECK таблицы знает только два вида).
func (p *qaLegacyParsed) sourceKind() string {
	if p.kind == "legacy_tz" {
		return "legacy_tz"
	}
	return "legacy_qa"
}

func legacyDateStr(t *qaxlsx.LegacyGroup) *string {
	if t.SentDate == nil {
		return nil
	}
	d := t.SentDate.Format("2006-01-02")
	return &d
}

// LegacyPreview разбирает файл и сверяет с БД; в БД ничего не пишет.
func (s *TenderQAService) LegacyPreview(ctx context.Context, sess *QASession, data []byte) (*QALegacyPreview, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	p, err := s.legacyParse(ctx, sess, data)
	if err != nil {
		return nil, err
	}
	cls, err := s.repo.LegacyClassify(ctx, sess.TenderNumber, p.res, p.resp)
	if err != nil {
		return nil, err
	}
	out := &QALegacyPreview{
		FileSHA256: p.sha, Kind: p.kind,
		Sheets: []QALegacySheetOut{}, Disputed: []QALegacyDisputedOut{}, ChangedItems: []QALegacyChangedItem{},
	}
	idx := map[string]int{}
	for _, sh := range p.res.Sheets {
		so := QALegacySheetOut{
			Sheet: sh.Name, Kind: sh.Kind, Direction: sh.Direction, DirectionRequired: sh.DirectionRequired,
			HeaderRow: sh.HeaderRow, Questions: sh.Questions, Answers: sh.Answers, Clarifications: sh.Clarifications,
			SkippedTemplateRows: sh.SkippedTemplateRows, ContinuationRows: sh.ContinuationRows, Groups: []QALegacyGroupOut{},
		}
		for i := range sh.Groups {
			g := sh.Groups[i]
			so.Groups = append(so.Groups, QALegacyGroupOut{Index: g.Index, Sent: g.Sent, SentDate: legacyDateStr(&g), Label: g.Label, Row: g.Row})
		}
		idx[sh.Name] = len(out.Sheets)
		out.Sheets = append(out.Sheets, so)
	}
	count := func(sheet string, c repository.QALegacyClass) {
		so := &out.Sheets[idx[sheet]]
		switch c.Status {
		case repository.QALegacyNew:
			so.New++
		case repository.QALegacyUnchanged:
			so.Unchanged++
		case repository.QALegacyChanged:
			so.Changed++
		}
	}
	for _, q := range p.res.Questions {
		c := cls.Questions[q.Key]
		count(q.Sheet, c)
		if q.Decision != "" {
			out.Sheets[idx[q.Sheet]].Decisions++
		}
		if c.Status == repository.QALegacyChanged {
			out.ChangedItems = append(out.ChangedItems, QALegacyChangedItem{Key: q.Key, Sheet: q.Sheet, Row: q.Row, What: c.What})
		}
		if r := p.resp[strings.TrimSpace(q.Responsible)].Review; r != "" {
			out.Disputed = append(out.Disputed, QALegacyDisputedOut{Sheet: q.Sheet, Row: q.Row, Reason: r})
		}
	}
	for _, c := range p.res.Clarifications {
		cl := cls.Clarifications[c.Key]
		count(c.Sheet, cl)
		if cl.Status == repository.QALegacyChanged {
			out.ChangedItems = append(out.ChangedItems, QALegacyChangedItem{Key: c.Key, Sheet: c.Sheet, Row: c.Row, What: cl.What})
		}
		if r := p.resp[strings.TrimSpace(c.Responsible)].Review; r != "" {
			out.Disputed = append(out.Disputed, QALegacyDisputedOut{Sheet: c.Sheet, Row: c.Row, Reason: r})
		}
	}
	for _, d := range p.res.Disputed {
		out.Disputed = append(out.Disputed, QALegacyDisputedOut{Sheet: d.Sheet, Row: d.Row, Reason: d.Reason})
	}
	t := &out.Totals
	for _, so := range out.Sheets {
		t.Questions += so.Questions
		t.Answers += so.Answers
		t.Decisions += so.Decisions
		t.Clarifications += so.Clarifications
		t.SkippedTemplateRows += so.SkippedTemplateRows
		t.ContinuationRows += so.ContinuationRows
		t.New += so.New
		t.Unchanged += so.Unchanged
		t.Changed += so.Changed
	}
	t.Disputed = len(out.Disputed)
	return out, nil
}

// legacyDirections решает, какие листы пишутся: QA с направлением (своим или выбранным), листы уточнений;
// остальные попадают в skipped.
func legacyDirections(res *qaxlsx.LegacyResult, chosen map[string]string) (map[string]string, []repository.QALegacySkippedSheet, error) {
	for name, d := range chosen {
		if d != qaxlsx.DirOutgoing && d != qaxlsx.DirIncoming {
			return nil, nil, qaValidation("Направление листа «%s»: outgoing или incoming", name)
		}
	}
	dirs := map[string]string{}
	skipped := []repository.QALegacySkippedSheet{}
	for _, sh := range res.Sheets {
		switch sh.Kind {
		case qaxlsx.SheetQA:
			dir := sh.Direction
			if c := chosen[sh.Name]; c != "" {
				dir = c
			}
			if dir == "" {
				skipped = append(skipped, repository.QALegacySkippedSheet{Sheet: sh.Name, Reason: "Направление листа не выбрано"})
				continue
			}
			dirs[sh.Name] = dir
		case qaxlsx.SheetTZEdit, qaxlsx.SheetSTU, qaxlsx.SheetCalcCheck:
			dirs[sh.Name] = ""
		}
	}
	return dirs, skipped, nil
}

// legacyFilter оставляет в результате только записываемые листы.
func legacyFilter(res *qaxlsx.LegacyResult, dirs map[string]string) *qaxlsx.LegacyResult {
	out := &qaxlsx.LegacyResult{}
	for _, sh := range res.Sheets {
		if _, ok := dirs[sh.Name]; ok {
			out.Sheets = append(out.Sheets, sh)
		}
	}
	for _, q := range res.Questions {
		if _, ok := dirs[q.Sheet]; ok {
			out.Questions = append(out.Questions, q)
		}
	}
	for _, c := range res.Clarifications {
		if _, ok := dirs[c.Sheet]; ok {
			out.Clarifications = append(out.Clarifications, c)
		}
	}
	for _, d := range res.Disputed {
		if _, ok := dirs[d.Sheet]; ok {
			out.Disputed = append(out.Disputed, d)
		}
	}
	return out
}

// legacyParsedJSON — компактный отчёт разбора для sources.parsed (без картинок и текстов).
func legacyParsedJSON(res *qaxlsx.LegacyResult, dirs map[string]string) []byte {
	type sheet struct {
		Sheet          string `json:"sheet"`
		Kind           string `json:"kind"`
		Direction      string `json:"direction,omitempty"`
		Questions      int    `json:"questions"`
		Answers        int    `json:"answers"`
		Clarifications int    `json:"clarifications"`
		Written        bool   `json:"written"`
	}
	out := struct {
		Sheets   []sheet               `json:"sheets"`
		Disputed []QALegacyDisputedOut `json:"disputed"`
	}{Sheets: []sheet{}, Disputed: []QALegacyDisputedOut{}}
	for _, sh := range res.Sheets {
		d, written := dirs[sh.Name]
		out.Sheets = append(out.Sheets, sheet{Sheet: sh.Name, Kind: sh.Kind, Direction: d, Questions: sh.Questions,
			Answers: sh.Answers, Clarifications: sh.Clarifications, Written: written})
	}
	for _, d := range res.Disputed {
		out.Disputed = append(out.Disputed, QALegacyDisputedOut{Sheet: d.Sheet, Row: d.Row, Reason: d.Reason})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return b
}

// LegacyApply записывает перенос. sha файла должен совпасть с предпросмотром.
func (s *TenderQAService) LegacyApply(ctx context.Context, sess *QASession, fileName string, data []byte, opts QALegacyOptions) (*repository.QALegacyApplyResult, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.ExpectedSHA256) == "" {
		return nil, qaValidation("Поле options.expected_sha256 обязательно")
	}
	if got := qaSHA256Hex(data); !strings.EqualFold(got, strings.TrimSpace(opts.ExpectedSHA256)) {
		return nil, repository.NewQAError(repository.QACodeLegacyChanged, "Файл изменился после предпросмотра — повторите предпросмотр")
	}
	p, err := s.legacyParse(ctx, sess, data)
	if err != nil {
		return nil, err
	}
	dirs, skipped, err := legacyDirections(p.res, opts.SheetDirection)
	if err != nil {
		return nil, err
	}
	name := QACleanText(fileName)
	if name == "" {
		name = "legacy.xlsx"
	}
	if len([]rune(name)) > qaMaxShort {
		name = string([]rune(name)[:qaMaxShort])
	}
	out, err := s.repo.ApplyLegacy(ctx, sess.TenderNumber, sess.Actor.UserID, repository.QALegacyApplyInput{
		Result: legacyFilter(p.res, dirs), Directions: dirs, Resp: p.resp, ApplyChanges: opts.ApplyChanges,
		SourceKind: p.sourceKind(), FileName: name, FileSHA256: p.sha, FileData: data, ParsedJSON: legacyParsedJSON(p.res, dirs),
	})
	if err != nil {
		return nil, fmt.Errorf("tenderQA.LegacyApply: %w", err)
	}
	out.SkippedSheets = append(out.SkippedSheets, skipped...)
	return out, nil
}
