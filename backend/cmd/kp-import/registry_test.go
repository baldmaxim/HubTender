package main

import (
	"strings"
	"testing"
)

const testCSV = "\ufeffстатус тендера;тендер;папка КП;путь на Google Диске;файл в архиве;размер в архиве;изменён на Диске (UTC);SHA-256;результат;ссылка на Google Документ\n" +
	"В работе;321. ЗУ 14-17 (ЛСР);002 Папка для загрузки КП;G:\\x\\КП.pdf;В работе/321. ЗУ 14-17 (ЛСР)/002 Папка для загрузки КП/14-15/Монолит/КП.pdf;341234;2026-11-19T05:59:28.340000+00:00;ABCDEF;Скопирован;\n" +
	"В работе;321. ЗУ 14-17 (ЛСР);002 Папка для загрузки КП;G:\\x\\кп.PDF;В работе/321. ЗУ 14-17 (ЛСР)/002 Папка для загрузки КП/14-15/Монолит/кп.PDF;1;2026-06-08T11:08:41+00:00;00;Скопирован;\n" +
	"В работе;309-310. Лот;001 Папка для загрузки КП;G:\\y;В работе/309-310. Лот/001 Папка для загрузки КП/Корень.xlsx;5;;11;Скопирован;\n" +
	"В работе;Без номера;002 Папка для загрузки КП;G:\\z;В работе/Без номера/002 Папка для загрузки КП/a.pdf;5;;11;Скопирован;\n" +
	"В работе;322. Х;002 Папка для загрузки КП;G:\\w;В работе/322. Х/002 Папка для загрузки КП/нет.pdf;5;;11;Скопирован;\n"

func TestParseAndPlan(t *testing.T) {
	rows, err := parseRegistry(strings.NewReader(testCSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("строк %d, ожидалось 5", len(rows))
	}
	if rows[0].SHA256 != "abcdef" || rows[0].Size != 341234 || rows[0].Modified == nil || rows[0].Modified.Location().String() != "UTC" {
		t.Fatalf("строка 0 разобрана неверно: %+v", rows[0])
	}
	if rows[2].Modified != nil {
		t.Errorf("пустая дата → nil")
	}
	has := func(n string) bool { return !strings.HasSuffix(n, "нет.pdf") }
	items, problems := plan(rows, has)
	if len(items) != 2 {
		t.Fatalf("к переносу %d, ожидалось 2: %+v", len(items), items)
	}
	if items[0].Number != "321" || items[0].Folder != "14-15/Монолит" || items[0].FileName != "КП.pdf" {
		t.Errorf("item0: %+v", items[0])
	}
	if items[1].Number != "309-310" || items[1].Folder != "" || items[1].FileName != "Корень.xlsx" {
		t.Errorf("item1 (001-папка): %+v", items[1])
	}
	// 2-я строка — дубль первой без учёта регистра; 4-я — нет номера; 5-я — нет в архиве.
	if len(problems) != 3 {
		t.Fatalf("проблем %d, ожидалось 3: %+v", len(problems), problems)
	}
}

func TestParseRegistryMissingColumn(t *testing.T) {
	if _, err := parseRegistry(strings.NewReader("а;б\n1;2\n")); err == nil {
		t.Fatal("ожидалась ошибка об отсутствующей колонке")
	}
}
