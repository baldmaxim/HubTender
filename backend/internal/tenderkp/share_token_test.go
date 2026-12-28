package tenderkp

import (
	"strings"
	"testing"
)

func TestNewShareToken(t *testing.T) {
	seen := map[string]bool{}
	counts := map[byte]int{}
	for i := 0; i < 2000; i++ {
		token, hash, err := NewShareToken()
		if err != nil {
			t.Fatal(err)
		}
		if len(token) != ShareTokenLen || ShareTokenLen != 12 || !ValidShareToken(token) {
			t.Fatalf("токен %q: длина %d", token, len(token))
		}
		for j := 0; j < len(token); j++ {
			if !strings.ContainsRune(shareAlphabet, rune(token[j])) {
				t.Fatalf("символ %q вне base62 в %q", token[j], token)
			}
			counts[token[j]]++
		}
		if hash != HashShareToken(token) || len(hash) != 64 || hash == token {
			t.Fatalf("хэш %q", hash)
		}
		if seen[token] {
			t.Fatal("повтор токена")
		}
		seen[token] = true
	}
	// Все 62 символа встречаются (24 000 символов; без смещения ≈387 на символ).
	if len(counts) != 62 {
		t.Fatalf("встретилось %d из 62 символов", len(counts))
	}
	for c, n := range counts {
		if n < 250 || n > 530 {
			t.Errorf("символ %q встретился %d раз при ожидании ≈387", c, n)
		}
	}
}

func TestHashShareToken(t *testing.T) {
	// sha256("abc")
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashShareToken("abc"); got != want {
		t.Fatalf("хэш %q, ожидался %q", got, want)
	}
}

func TestValidShareToken(t *testing.T) {
	cases := map[string]bool{
		"A1b2C3d4E5f6":          true,
		"000000000000":          true,
		"zzzzzzzzzzzz":          true,
		"":                      false,
		"A1b2C3d4E5f":           false, // 11
		"A1b2C3d4E5f67":         false, // 13
		"A1b2C3d4E5f-":          false,
		"A1b2C3d4E5f_":          false,
		"A1b2C3d4E5f=":          false,
		"A1b2C3d4E5f ":          false,
		"A1b2C3d4E5\n":          false,
		"A1b2C3d4Eыы":           false, // 12 байт, но не ASCII
		strings.Repeat("A", 43): false, // прежний формат base64url
	}
	for in, want := range cases {
		if got := ValidShareToken(in); got != want {
			t.Errorf("ValidShareToken(%q)=%v, ожидалось %v", in, got, want)
		}
	}
}

func TestValidShareTTL(t *testing.T) {
	for days, want := range map[int]bool{1: true, 7: true, 30: true, 90: true, 0: true, -1: false, 2: false, 14: false, 31: false, 365: false} {
		if got := ValidShareTTL(days); got != want {
			t.Errorf("ValidShareTTL(%d)=%v, ожидалось %v", days, got, want)
		}
	}
}

func TestShareTokenFromLink(t *testing.T) {
	const tok = "A1b2C3d4E5f6"
	for _, link := range []string{
		"https://kp.su10.ru/" + tok,
		"https://gp.su10.ru/k/" + tok + "/",
		"/k/" + tok,
		"http://any.host/k/" + tok + "?utm=1",
		"https://kp.su10.ru/" + tok + "#page=2",
		"https://kp.su10.ru/" + tok + "/?a=/b",
	} {
		if got, ok := ShareTokenFromLink(link); !ok || got != tok {
			t.Errorf("ShareTokenFromLink(%q)=%q,%v", link, got, ok)
		}
	}
	for _, link := range []string{
		"", tok, "нет ссылки",
		"https://kp.su10.ru/" + tok + "7",     // 13 символов
		"https://kp.su10.ru/" + tok[:11],      // 11
		"https://kp.su10.ru/" + tok + "/view", // не последний сегмент
		"https://drive.google.com/file/d/1AbCdEfGhIjKlMnOpQrStUvWxYz012345/view",
	} {
		if got, ok := ShareTokenFromLink(link); ok {
			t.Errorf("ShareTokenFromLink(%q)=%q, ожидалось отсутствие", link, got)
		}
	}
}
