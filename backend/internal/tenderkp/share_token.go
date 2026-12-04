package tenderkp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

// Внешние ссылки на файлы КП (docs/TENDER_KP.md, «Внешние ссылки»): токен и срок.

const (
	// ShareTokenLen — длина токена: 12 символов base62 (≈71 бит).
	ShareTokenLen = 12
	shareAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	// shareRejectFrom — байты ≥ 248 (= 62*4) отбрасываются: остаток по модулю 62 иначе смещён.
	shareRejectFrom = 248
)

// ShareTTLDays — допустимые сроки действия ссылки в днях.
var ShareTTLDays = map[int]bool{1: true, 7: true, 30: true}

// NewShareToken возвращает случайный токен (12 символов base62, rejection sampling без
// смещения) и sha256 hex от него. В БД хранится только хэш; токен отдаётся один раз.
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

// ValidShareTTL — срок ссылки допустим: 1, 7 или 30 дней.
func ValidShareTTL(days int) bool { return ShareTTLDays[days] }
