package qamatch

import (
	"strings"
	"testing"
)

type wantFrag struct {
	no   int // 0 — без номера
	text string
}

func checkFrags(t *testing.T, got []EmailFragment, want []wantFrag) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("фрагментов %d, ожидалось %d: %+v", len(got), len(want), got)
	}
	for i, g := range got {
		if g.Index != i+1 {
			t.Errorf("[%d] Index = %d", i, g.Index)
		}
		switch {
		case want[i].no == 0 && g.FormNo != nil:
			t.Errorf("[%d] ожидался фрагмент без номера, получен %d", i, *g.FormNo)
		case want[i].no != 0 && (g.FormNo == nil || *g.FormNo != want[i].no):
			t.Errorf("[%d] номер = %v, ожидался %d", i, g.FormNo, want[i].no)
		}
		if !strings.HasPrefix(g.Text, want[i].text) {
			t.Errorf("[%d] текст %q не начинается с %q", i, g.Text, want[i].text)
		}
	}
}

func TestSplitEmailDotAndParen(t *testing.T) {
	text := "Добрый день!\r\nОтветы ниже.\r\n\r\n" +
		"1. Разрешение на строительство не получено,\r\nпланируемый срок — сентябрь 2027.\r\n" +
		"2) НТС предусмотрено, в зоне ответственности Заказчика.\r\n" +
		"3. Геотехнический мониторинг — в зоне Заказчика.\r\n\r\nС уважением, Иванов"
	got := SplitEmail(text)
	checkFrags(t, got, []wantFrag{
		{1, "Разрешение на строительство не получено,\nпланируемый срок"},
		{2, "НТС предусмотрено"},
		{3, "Геотехнический мониторинг"},
	})
	if !strings.HasSuffix(got[2].Text, "С уважением, Иванов") {
		t.Errorf("подпись остаётся в последнем фрагменте: %q", got[2].Text)
	}
}

func TestSplitEmailLongGreetingKept(t *testing.T) {
	text := "Здравствуйте, Максим! Направляем вам ответы на вопросы по тендеру в соответствии с вашим письмом от 19.11.2026.\n" +
		"1. Да, предоставим позже.\n2. Нет."
	got := SplitEmail(text)
	checkFrags(t, got, []wantFrag{
		{0, "Здравствуйте, Максим!"},
		{1, "Да, предоставим позже."},
		{2, "Нет."},
	})
}

func TestSplitEmailSignAndWordMarkers(t *testing.T) {
	text := "№1. Входит в состав работ ГП.\n" +
		"№ 2) Не входит.\n" +
		"№3 Предоставим позднее\n" +
		"Вопрос 4: Просим уточнить фундаменты. Ответ: да.\n" +
		"Ответ № 5 — планируемый срок январь 2027"
	got := SplitEmail(text)
	checkFrags(t, got, []wantFrag{
		{1, "Входит в состав работ ГП."},
		{2, "Не входит."},
		{3, "Предоставим позднее"},
		{4, "Просим уточнить фундаменты."},
		{5, "планируемый срок январь 2027"},
	})
}

func TestSplitEmailNoNumbering(t *testing.T) {
	text := "Коллеги, по вопросам тендера сообщаем: разрешение получим в сентябре, мощность 2 МВт.\nВсё остальное позже."
	got := SplitEmail(text)
	if len(got) != 1 || got[0].FormNo != nil || got[0].Index != 1 || !strings.Contains(got[0].Text, "Всё остальное позже.") {
		t.Fatalf("got %+v", got)
	}
	if SplitEmail("  \n\r\n ") != nil {
		t.Error("пустое письмо — без фрагментов")
	}
}

func TestSplitEmailIgnoresNonMarkers(t *testing.T) {
	text := "1. Срок: до 12.05.2027, объём 1.5 тыс. м3.\n" +
		"Смотрите п. 5.2.1.1 ТЗ и 2025 год.\n" +
		"Вопросы по разделу ЭОМ остаются.\n" +
		"2. Нет."
	got := SplitEmail(text)
	checkFrags(t, got, []wantFrag{
		{1, "Срок: до 12.05.2027"},
		{2, "Нет."},
	})
	if !strings.Contains(got[0].Text, "Вопросы по разделу ЭОМ остаются.") {
		t.Errorf("строка «Вопросы…» не маркер: %q", got[0].Text)
	}
}

func TestSplitEmailEmptyFragmentsDropped(t *testing.T) {
	got := SplitEmail("1.   \n2. Ответ на второй\n3.\n")
	checkFrags(t, got, []wantFrag{{2, "Ответ на второй"}})
	if got[0].Index != 1 {
		t.Errorf("Index считается по выданным фрагментам: %d", got[0].Index)
	}
}
