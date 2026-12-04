package services

import "testing"

func TestTenderKPShareURL(t *testing.T) {
	const token = "A1b2C3d4E5f6"
	cases := []struct {
		name  string
		build func() *TenderKPService
		want  string
	}{
		{"app base: /k/", func() *TenderKPService {
			return (&TenderKPService{}).WithBaseURL("https://gp.su10.ru/")
		}, "https://gp.su10.ru/k/" + token},
		{"app base empty: relative", func() *TenderKPService {
			return &TenderKPService{}
		}, "/k/" + token},
		{"share base", func() *TenderKPService {
			return (&TenderKPService{}).WithBaseURL("https://gp.su10.ru").WithShareBaseURL("https://kp.su10.ru/")
		}, "https://kp.su10.ru/" + token},
		{"share base empty: fallback to app base", func() *TenderKPService {
			return (&TenderKPService{}).WithBaseURL("https://gp.su10.ru").WithShareBaseURL("")
		}, "https://gp.su10.ru/k/" + token},
	}
	for _, c := range cases {
		if got := c.build().shareURL(token); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
