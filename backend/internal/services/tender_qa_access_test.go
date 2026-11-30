package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

func TestDecideQAActor(t *testing.T) {
	pages := func(p ...string) []byte { b, _ := json.Marshal(p); return b }
	cases := []struct {
		name        string
		role        string
		allowed     []byte
		participant bool
		coordinator bool
	}{
		{"администратор с урезанными страницами — участник", "administrator", pages("/positions"), true, true},
		{"директор с урезанными страницами — участник", "director", pages("/positions"), true, true},
		{"разработчик — участник и координатор", "developer", pages("/library"), true, true},
		{"инженер с /tenders", "engineer", pages("/tenders", "/positions"), true, false},
		{"инженер только с /positions — участник", "engineer", pages("/positions"), true, false},
		{"инженер без /tenders и /positions", "engineer", pages("/library"), false, false},
		{"инженер, пустой allowed_pages — полный доступ", "engineer", pages(), true, false},
		{"инженер, allowed_pages NULL — полный доступ", "engineer", nil, true, false},
		{"ведущий инженер с /tenders — координатор", "veduschiy_inzhener", pages("/tenders"), true, true},
		{"ведущий инженер только с /positions — координатор", "veduschiy_inzhener", pages("/positions"), true, true},
		{"ведущий инженер без /tenders и /positions — не участник", "veduschiy_inzhener", pages("/library"), false, false},
		{"старший группы с /tenders — координатор", "senior_group", pages("/tenders"), true, true},
		{"генеральный директор с /tenders — координатор", "general_director", pages("/tenders"), true, true},
		{"генеральный директор без /tenders — не участник", "general_director", pages("/costs"), false, false},
		{"неизвестная роль с /tenders — только участник", "intern", pages("/tenders"), true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := DecideQAActor("u1", c.role, c.allowed)
			if a.IsParticipant != c.participant || a.IsCoordinator != c.coordinator {
				t.Fatalf("participant=%v coordinator=%v, ожидалось %v/%v", a.IsParticipant, a.IsCoordinator, c.participant, c.coordinator)
			}
		})
	}
}

func TestQACoordinatorRolesConstant(t *testing.T) {
	for _, r := range []string{"administrator", "developer", "director", "general_director", "veduschiy_inzhener", "senior_group"} {
		if !QACoordinatorRoles[r] {
			t.Errorf("роль %s должна быть координаторской", r)
		}
	}
	if QACoordinatorRoles["engineer"] || len(QACoordinatorRoles) != 6 {
		t.Errorf("состав QACoordinatorRoles неверен: %v", QACoordinatorRoles)
	}
}

func TestQADelegatedTokenForbiddenBeforeDB(t *testing.T) {
	// Токен OAuth/MCP отклоняется до обращения к БД (repo == nil не используется).
	svc := NewTenderQAService(nil)
	_, err := svc.Open(context.Background(), QAPrincipal{UserID: "u", Delegated: true}, "t")
	qe, ok := err.(*repository.QAError)
	if !ok || qe.Code != repository.QACodeForbidden {
		t.Fatalf("ожидался QA_FORBIDDEN, получено %v", err)
	}
	if _, err := svc.RegistryAnchor(context.Background(), QAPrincipal{UserID: "u", Delegated: true}, "r"); err == nil {
		t.Fatal("якорь для токена должен отклоняться")
	}
	if _, err := svc.Me(context.Background(), QAPrincipal{UserID: "u", Delegated: true}, "t"); err == nil {
		t.Fatal("me для токена должен отклоняться")
	}
}

func TestQACleanTextAndFileName(t *testing.T) {
	if got := QACleanText("  а\x00б\r\nв\x07\tг\r  "); got != "аб\nв\tг" {
		t.Errorf("QACleanText = %q", got)
	}
	names := map[string]string{
		`../../etc/passwd`:       "passwd",
		`C:\Users\x\отчёт.xlsx`:  "отчёт.xlsx",
		"a\x00b\n.png":           "ab.png",
		"":                       "file",
		"..":                     "file",
		strings.Repeat("я", 300): strings.Repeat("я", 200),
	}
	for in, want := range names {
		if got := QASanitizeFileName(in); got != want {
			t.Errorf("QASanitizeFileName(%q) = %q, ожидалось %q", in, got, want)
		}
	}
	if m := QADetectMime([]byte("<html><script>alert(1)</script>")); m != "text/html" {
		t.Errorf("mime html = %q", m)
	}
	if m := QADetectMime([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")); m != "image/png" {
		t.Errorf("mime png = %q", m)
	}
}

func TestParseQAFields(t *testing.T) {
	raw := func(s string) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	got, err := parseQAFields(raw(`{"text":" Вопрос\u0000 ","section":"","responsible_id":null,"basis":"  осн  "}`), qaQuestionFieldSpec)
	if err != nil {
		t.Fatal(err)
	}
	if got["text"] != "Вопрос" || got["section"] != nil || got["responsible_id"] != nil || got["basis"] != "осн" {
		t.Errorf("неверный разбор: %#v", got)
	}
	bad := []string{
		`{"text":""}`, `{"text":null}`, `{"text":123}`, `{"responsible_id":"не-uuid"}`,
		`{"section":"` + strings.Repeat("x", 501) + `"}`,
	}
	for _, b := range bad {
		if _, err := parseQAFields(raw(b), qaQuestionFieldSpec); err == nil {
			t.Errorf("тело %.40s… должно отклоняться", b)
		}
	}
	if _, err := ParseQARowVersion(raw(`{}`)); err == nil {
		t.Error("row_version обязателен")
	}
	if _, err := ParseQARowVersion(raw(`{"row_version":0}`)); err == nil {
		t.Error("row_version=0 недопустим")
	}
	if n, err := ParseQARowVersion(raw(`{"row_version":3}`)); err != nil || n != 3 {
		t.Errorf("row_version=3: %d %v", n, err)
	}
}
