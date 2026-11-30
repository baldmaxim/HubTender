package services

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Привязка исходного имени ответственного из таблицы («Иванов А.А.») к учётке по users.full_name:
// фамилия + инициалы (§8). Кандидаты — все одобренные пользователи, включая отключённых. Точка после инициалов
// не обязательна, одна инициала допустима. Нет совпадений — имя остаётся текстом без сверки (для истории это
// нормально); несколько — имя остаётся текстом, запись уходит на сверку.

type qaPersonName struct {
	surname  string
	initials []rune
}

// qaPersonTokens делит имя на слова: точки и запятые — разделители, регистр и «ё» не учитываются.
func qaPersonTokens(s string) []string {
	s = strings.ReplaceAll(strings.ToLower(s), "ё", "е")
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' })
}

// qaParseSourceName: фамилия — первое слово из двух и более букв, инициалы — первые буквы остальных слов по порядку
// («А.А. Иванов», «Иванов А. А.», «Иванов Алексей»).
func qaParseSourceName(raw string) (qaPersonName, bool) {
	toks := qaPersonTokens(raw)
	var p qaPersonName
	found := false
	for _, t := range toks {
		r := []rune(t)
		if !found && len(r) >= 2 {
			p.surname, found = t, true
			continue
		}
		if len(r) > 0 {
			p.initials = append(p.initials, r[0])
		}
	}
	return p, found
}

// QAMatchResponsible ищет учётку по исходному имени. Возвращает (id, "") при одном совпадении,
// при неоднозначности ("", причина сверки), при отсутствии совпадений и пустом имени — ("", "").
func QAMatchResponsible(raw string, users []repository.QAUser) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	src, ok := qaParseSourceName(raw)
	if !ok {
		return "", ""
	}
	var hits []string
	for _, u := range users {
		toks := qaPersonTokens(u.FullName)
		if len(toks) == 0 || toks[0] != src.surname {
			continue
		}
		match := true
		for i, ini := range src.initials {
			if i+1 >= len(toks) || []rune(toks[i+1])[0] != ini {
				match = false
				break
			}
		}
		if match {
			hits = append(hits, u.ID)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], ""
	case 0:
		return "", ""
	}
	return "", fmt.Sprintf("Ответственный неоднозначен: «%s»", raw)
}
