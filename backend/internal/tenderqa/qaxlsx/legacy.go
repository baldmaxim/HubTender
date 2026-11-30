package qaxlsx

// ParseLegacy разбирает выгрузку Google Sheets (xlsx) со старыми вопросами-ответами и уточнениями по ТЗ
// (docs/TENDER_QA.md §8). Ничего не пишет и не сопоставляет с пользователями: Responsible — исходное имя.
// Листы с направлением direction_required разбираются, но решение о записи принимает вызывающий сервис.
func ParseLegacy(data []byte) (*LegacyResult, error) {
	w, err := OpenWorkbook(data, Limits{})
	if err != nil {
		return nil, err
	}
	defer w.Close()

	res := &LegacyResult{}
	for _, name := range w.names {
		sd := w.sheets[name]
		lay := detectLegacyLayout(sd.rows)
		sh := LegacySheet{Name: name, Kind: lay.kind, HeaderRow: lay.headerRow}
		switch lay.kind {
		case SheetQA:
			sh.Direction, sh.DirectionRequired = detectDirection(name, lay.questionHeader)
			w.parseQASheet(name, sd, lay, &sh, res)
		case SheetTZEdit, SheetSTU, SheetCalcCheck:
			w.parseClarSheet(name, sd, lay, &sh, res)
		}
		res.Sheets = append(res.Sheets, sh)
	}
	return res, nil
}
