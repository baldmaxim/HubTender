package tenderkp

import "testing"

func TestNormalizeFolder(t *testing.T) {
	ok := map[string]string{
		"":             "",
		"  ":           "",
		"Механика":     "Механика",
		" Механика / ": "Механика",
		`14-15\Гидроизоляция, кровля, сваи`: "14-15/Гидроизоляция, кровля, сваи",
		"/a//b/":       "a/b",
		" a / b \\ c ": "a/b/c",
	}
	for in, want := range ok {
		got, err := NormalizeFolder(in)
		if err != nil || got != want {
			t.Errorf("NormalizeFolder(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{".", "a/../b", "..", `a\.\b`, "a\x00b", "a\nb", string([]byte{0xff, 'a'})} {
		if _, err := NormalizeFolder(in); !IsInvalid(err) {
			t.Errorf("NormalizeFolder(%q) должен вернуть InvalidError, got %v", in, err)
		}
	}
	long := make([]rune, MaxFolderLen)
	for i := range long {
		long[i] = 'ы'
	}
	if _, err := NormalizeFolder(string(long)); err != nil {
		t.Errorf("300 рун допустимо: %v", err)
	}
	if _, err := NormalizeFolder(string(long) + "ы"); !IsInvalid(err) {
		t.Errorf("301 руна — ошибка, got %v", err)
	}
}

func TestNormalizeFileName(t *testing.T) {
	ok := map[string]string{
		"КП ООО Х.pdf":     "КП ООО Х.pdf",
		`  C:\dir\КП.pdf `: "КП.pdf",
		"a/b/c.xlsx":       "c.xlsx",
		"КП Вергер (Грин Голд) .xlsx": "КП Вергер (Грин Голд) .xlsx",
	}
	for in, want := range ok {
		got, err := NormalizeFileName(in)
		if err != nil || got != want {
			t.Errorf("NormalizeFileName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", ".", "..", "a/..", "a\x00.pdf"} {
		if _, err := NormalizeFileName(in); !IsInvalid(err) {
			t.Errorf("NormalizeFileName(%q) должен вернуть InvalidError, got %v", in, err)
		}
	}
	long := make([]rune, MaxFileNameLen+1)
	for i := range long {
		long[i] = 'я'
	}
	if _, err := NormalizeFileName(string(long)); !IsInvalid(err) {
		t.Errorf("256 рун — ошибка, got %v", err)
	}
}

func TestTenderNumber(t *testing.T) {
	cases := map[string]string{
		"321. ЗУ 14-17, 35-36 (ЛСР)": "321",
		"309-310. Лот 7":             "309-310",
		"313. ЛОТ 31 (ЛСР)":          "313",
		"308. ВГК№5 (Балчуг) v.2":    "308",
		" 346. ЖК Начало (Донстрой)": "346",
	}
	for in, want := range cases {
		if got, ok := TenderNumber(in); !ok || got != want {
			t.Errorf("TenderNumber(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "ЖК Начало", "321 ЗУ", "321.4", "-5. x", "a321. x"} {
		if got, ok := TenderNumber(in); ok && in != "321.4" {
			t.Errorf("TenderNumber(%q) = %q, должно не совпасть", in, got)
		}
	}
}

func TestFolderFromArchivePath(t *testing.T) {
	cases := []struct{ path, status, tender, kp, folder, name string }{
		{"В работе/321. ЗУ/002 Папка для загрузки КП/14-15/Монолит/КП.pdf", "В работе", "321. ЗУ", "002 Папка для загрузки КП", "14-15/Монолит", "КП.pdf"},
		{"В работе/321. ЗУ/002 Папка для загрузки КП/КП.pdf", "В работе", "321. ЗУ", "002 Папка для загрузки КП", "", "КП.pdf"},
		{"В работе/345. Р/001 Папка для загрузки КП/CC/АУСАД/f.xlsx", "В работе", "345. Р", "001 Папка для загрузки КП", "CC/АУСАД", "f.xlsx"},
		// нет сегмента «папка КП» — путь после «<статус>/<тендер>/»
		{"В работе/345. Р/Прочее/f.xlsx", "В работе", "345. Р", "002 Папка для загрузки КП", "Прочее", "f.xlsx"},
		{"В работе/345. Р/f.xlsx", "В работе", "345. Р", "", "", "f.xlsx"},
	}
	for _, c := range cases {
		f, n, err := FolderFromArchivePath(c.path, c.status, c.tender, c.kp)
		if err != nil || f != c.folder || n != c.name {
			t.Errorf("%q → (%q, %q, %v); want (%q, %q)", c.path, f, n, err, c.folder, c.name)
		}
	}
	if _, _, err := FolderFromArchivePath("s/t/002 Папка для загрузки КП/../x.pdf", "s", "t", "002 Папка для загрузки КП"); !IsInvalid(err) {
		t.Errorf("«..» в пути — ошибка, got %v", err)
	}
}

func TestResolveMime(t *testing.T) {
	cases := []struct{ ct, name, want string }{
		{"application/pdf", "x.bin", "application/pdf"},
		{"image/png; charset=binary", "x", "image/png"},
		{"", "КП.PDF", "application/pdf"},
		{"application/octet-stream", "a.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"", "noext", "application/octet-stream"},
		{"garbage//;;", "a.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"", "a.unknownext", "application/octet-stream"},
	}
	for _, c := range cases {
		if got := ResolveMime(c.ct, c.name); got != c.want {
			t.Errorf("ResolveMime(%q, %q) = %q; want %q", c.ct, c.name, got, c.want)
		}
	}
}
