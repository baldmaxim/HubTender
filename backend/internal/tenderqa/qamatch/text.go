// Пакет qamatch — чистые функции сопоставления ответов с вопросами (без БД и HTTP).
package qamatch

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"
	"unicode/utf8"
)

// minWordRunes — минимальная длина слова (в буквах/цифрах), участвующего в сходстве.
const minWordRunes = 3

// Normalize: нижний регистр, ё→е, остаются только буквы и цифры, пробелы схлопнуты.
func Normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := true // чтобы не ставить ведущий пробел
	for _, r := range s {
		r = unicode.ToLower(r)
		if r == 'ё' {
			r = 'е'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// TextHash — sha256 (hex) от нормализованного текста.
func TextHash(s string) string {
	norm := Normalize(s)
	if norm == "" {
		// Ответ из одних знаков («+», «—»): хэшируем сам текст, иначе все такие ответы совпадут.
		norm = "raw:" + strings.TrimSpace(s)
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

// wordSet — множество слов длиной ≥ 3 символов из нормализованного текста.
func wordSet(norm string) map[string]struct{} {
	set := make(map[string]struct{})
	for _, w := range strings.Fields(norm) {
		if utf8.RuneCountInString(w) >= minWordRunes {
			set[w] = struct{}{}
		}
	}
	return set
}

// Similarity — коэффициент Жаккара по словам ≥ 3 букв (0..1).
// Пустые множества дают 0; при совпадении нормализованных текстов целиком — 1
// (так короткие ответы вида «да» не теряют точного совпадения).
func Similarity(a, b string) float64 {
	na, nb := Normalize(a), Normalize(b)
	if na == "" || nb == "" {
		return 0
	}
	if na == nb {
		return 1
	}
	sa, sb := wordSet(na), wordSet(nb)
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	inter := 0
	for w := range sa {
		if _, ok := sb[w]; ok {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}
