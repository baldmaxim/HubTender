package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/su10/hubtender/backend/internal/tenderkp"
)

// Реестр КП: «Реестр КП.csv» в корне архива (UTF-8 с BOM, разделитель «;»).

const (
	registryName = "Реестр КП.csv"

	colStatus   = "статус тендера"
	colTender   = "тендер"
	colKPFolder = "папка КП"
	colSrcPath  = "путь на Google Диске"
	colArchive  = "файл в архиве"
	colSize     = "размер в архиве"
	colModified = "изменён на Диске (UTC)"
	colSHA      = "SHA-256"
)

// regRow — строка реестра (поля, которые нужны переносу).
type regRow struct {
	Line        int // номер строки в CSV (с 1, заголовок — 1)
	Status      string
	Tender      string
	KPFolder    string
	SourcePath  string
	ArchivePath string
	Size        int64
	Modified    *time.Time
	SHA256      string
}

// parseRegistry читает CSV; колонки ищутся по имени заголовка.
func parseRegistry(r io.Reader) ([]regRow, error) {
	cr := csv.NewReader(r)
	cr.Comma = ';'
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	head, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("заголовок реестра: %w", err)
	}
	idx := map[string]int{}
	for i, h := range head {
		idx[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	for _, c := range []string{colStatus, colTender, colKPFolder, colSrcPath, colArchive, colSize, colModified, colSHA} {
		if _, ok := idx[c]; !ok {
			return nil, fmt.Errorf("в реестре нет колонки «%s»", c)
		}
	}
	var out []regRow
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("реестр, строка %d: %w", line, err)
		}
		get := func(c string) string {
			if i := idx[c]; i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		row := regRow{
			Line: line, Status: get(colStatus), Tender: get(colTender), KPFolder: get(colKPFolder),
			SourcePath: get(colSrcPath), ArchivePath: get(colArchive), SHA256: strings.ToLower(get(colSHA)),
		}
		if row.Size, err = strconv.ParseInt(get(colSize), 10, 64); err != nil {
			row.Size = -1
		}
		if m := get(colModified); m != "" {
			if t, err := time.Parse(time.RFC3339Nano, m); err == nil {
				t = t.UTC()
				row.Modified = &t
			}
		}
		out = append(out, row)
	}
}

// item — файл к переносу: строка реестра с вычисленными номером, разделом и именем.
type item struct {
	Row      regRow
	Number   string
	Folder   string
	FileName string
}

// problem — строка реестра, которую нельзя разобрать (в отчёт, перенос продолжается).
type problem struct {
	Line   int
	Reason string
}

// plan превращает строки реестра в файлы; has(name) сообщает, есть ли запись в архиве.
// Дубли (номер, раздел, имя без учёта регистра) внутри реестра отбрасываются в problems.
func plan(rows []regRow, has func(string) bool) (items []item, problems []problem) {
	seen := map[string]bool{}
	for _, r := range rows {
		num, ok := tenderkp.TenderNumber(r.Tender)
		if !ok {
			problems = append(problems, problem{r.Line, "нет номера тендера в «" + r.Tender + "»"})
			continue
		}
		if r.ArchivePath == "" || !has(r.ArchivePath) {
			problems = append(problems, problem{r.Line, "файла нет в архиве: " + r.ArchivePath})
			continue
		}
		folder, name, err := tenderkp.FolderFromArchivePath(r.ArchivePath, r.Status, r.Tender, r.KPFolder)
		if err != nil {
			problems = append(problems, problem{r.Line, err.Error() + ": " + r.ArchivePath})
			continue
		}
		key := num + "\x00" + folder + "\x00" + strings.ToLower(name)
		if seen[key] {
			problems = append(problems, problem{r.Line, "дубль в реестре (раздел + имя): " + r.ArchivePath})
			continue
		}
		seen[key] = true
		items = append(items, item{Row: r, Number: num, Folder: folder, FileName: name})
	}
	return items, problems
}
