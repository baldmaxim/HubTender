package qaxlsx

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

var (
	reDateDMY   = regexp.MustCompile(`(\d{1,2})\.(\d{1,2})\.(\d{4})`)
	reSerialNum = regexp.MustCompile(`^\d+(\.\d+)?$`)
)

// excelEpoch — нулевая дата Excel (система 1900 с учётом «високосного» 1900).
var excelEpoch = time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)

// parseLegacyDate разбирает Excel-серийное число (46344) и строку dd.mm.yyyy (в том числе внутри текста).
// ok=false и пустая строка raw означают «даты нет»; непустая нераспознанная — нужна сверка.
func parseLegacyDate(raw string) (t *time.Time, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true
	}
	if reSerialNum.MatchString(raw) {
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil || f < 1 || f > 2958465 { // 31.12.9999
			return nil, false
		}
		d := excelEpoch.AddDate(0, 0, int(f))
		return &d, true
	}
	if m := reDateDMY.FindStringSubmatch(raw); m != nil {
		day, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		year, _ := strconv.Atoi(m[3])
		d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if d.Day() == day && int(d.Month()) == month {
			return &d, true
		}
	}
	return nil, false
}

// dateISO — дата для хэша: ISO или пусто.
func dateISO(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// hashNorm — значение поля для хэша: \r\n→\n, без краевых пробелов.
func hashNorm(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(s)
}

// hashFields — sha256 hex от значимых полей в фиксированном порядке (разделитель \x1f).
func hashFields(fields ...string) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = hashNorm(f)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:])
}

// textKeyPart — «t:<16 hex sha256(normalize(текст))>» для записей без номера.
func textKeyPart(text string) string {
	sum := sha256.Sum256([]byte(qamatch.Normalize(text)))
	return "t:" + hex.EncodeToString(sum[:])[:16]
}

// joinReview склеивает причины сверки.
func joinReview(cur, add string) string {
	if cur == "" {
		return add
	}
	if strings.Contains(cur, add) {
		return cur
	}
	return cur + "; " + add
}

// appendText дописывает продолжение через \n.
func appendText(cur, add string) string {
	add = strings.TrimSpace(add)
	if add == "" {
		return cur
	}
	if cur == "" {
		return add
	}
	return cur + "\n" + add
}

// normalizeNumber приводит «27.0» / «27.» к «27».
func normalizeNumber(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ".0")
	return strings.TrimSuffix(s, ".")
}
