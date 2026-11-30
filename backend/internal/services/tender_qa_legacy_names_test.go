package services

import (
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

func TestQAMatchResponsible(t *testing.T) {
	users := []repository.QAUser{
		{ID: "u1", FullName: "Иванов Алексей Александрович"},
		{ID: "u2", FullName: "Петров Борис Борисович"},
		{ID: "u3", FullName: "Петров Борис Игоревич"},
		{ID: "u4", FullName: "Сидорова Ёлка Петровна"},
		{ID: "u5", FullName: "Иванов Игорь Иванович"},
	}
	cases := []struct {
		raw, id, reviewPart string
	}{
		{"Иванов А.А.", "u1", ""},
		{"иванов а. а.", "u1", ""},
		{"А.А. Иванов", "u1", ""},
		{"Иванов Алексей", "u1", ""},
		{"Иванов И.И.", "u5", ""},
		{"Иванов", "", "неоднозначен"}, // две учётки с фамилией
		{"Петров Б.Б.", "u2", ""},
		{"Петров Б.", "", "неоднозначен"},
		{"Петров Б.И.", "u3", ""},          // различает отчество
		{"Сидорова Е.П.", "u4", ""},        // ё/е
		{"Козлов К.К.", "", "не найден"},   // нет такой фамилии
		{"Иванов Б.Б.", "", "не найден"},   // фамилия есть, инициалы нет
		{"Иванов А.А.А.", "", "не найден"}, // лишние инициалы
		{"", "", ""},
		{"  ", "", ""},
		{"А.А.", "", "не найден"}, // фамилии нет
	}
	for _, c := range cases {
		id, review := QAMatchResponsible(c.raw, users)
		if id != c.id || (c.reviewPart == "") != (review == "") || !strings.Contains(review, c.reviewPart) {
			t.Errorf("%q → (%q, %q), ожидалось id=%q, причина содержит %q", c.raw, id, review, c.id, c.reviewPart)
		}
	}
}
