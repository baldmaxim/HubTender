package tenderkp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

// Внешние ссылки на файлы КП (docs/TENDER_KP.md, «Внешние ссылки»): токен и срок.

const (
	// ShareTokenLen — длина токена: 12 символов base62 (≈71 бит).
	ShareTokenLen = 12
	shareAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	// shareRejectFrom — байты ≥ 248 (= 62*4) отбрасываются: остаток по модулю 62 иначе смещён.
	shareRejectFrom = 248
)

// ShareTTLPermanent — ttl_days постоянной (бессрочной) ссылки.
const ShareTTLPermanent = 0

// ShareTTLDays — допустимые сроки действия ссылки в днях (0 — бессрочно).
var ShareTTLDays = map[int]bool{ShareTTLPermanent: true, 1: true, 7: true, 30: true, 90: true}

// NewShareToken возвращает случайный токен (12 символов base62, rejection sampling без
// смещения) и sha256 hex от него. У ссылки со сроком в БД хранится только хэш (токен отдаётся
// один раз), у постоянной — ещё и сам токен, чтобы показывать ссылку повторно.
func NewShareToken() (token, hash string, err error) {
	out := make([]byte, 0, ShareTokenLen)
	buf := make([]byte, 32)
	for len(out) < ShareTokenLen {
		if _, err = rand.Read(buf); err != nil {
			return "", "", err
		}
		for _, b := range buf {
			if b >= shareRejectFrom {
				continue
			}
			out = append(out, shareAlphabet[int(b)%len(shareAlphabet)])
			if len(out) == ShareTokenLen {
				break
			}
		}
	}
	token = string(out)
	return token, HashShareToken(token), nil
}

// HashShareToken — sha256 hex строки токена (одинаково при создании и поиске).
func HashShareToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ValidShareToken — токен: ровно 12 символов base62 (проверка до обращения к БД).
func ValidShareToken(token string) bool {
	if len(token) != ShareTokenLen {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// shareLinkTokenRe — токен в последнем сегменте пути ссылки (допустимы хвостовой /, query и fragment).
var shareLinkTokenRe = regexp.MustCompile(`/([0-9A-Za-z]{12})/?(?:[?#].*)?$`)

// ShareTokenFromLink извлекает из адреса кандидата в токен ссылки. Домен не проверяется:
// наша ли это ссылка, решает совпадение хэша с БД.
func ShareTokenFromLink(link string) (string, bool) {
	m := shareLinkTokenRe.FindStringSubmatch(link)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// ValidShareTTL — срок ссылки допустим: 0 (бессрочно), 1, 7, 30 или 90 дней.
func ValidShareTTL(days int) bool { return ShareTTLDays[days] }
