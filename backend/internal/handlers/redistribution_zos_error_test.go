package handlers

import (
	"fmt"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/calc"
)

// Save: нераспределимый ЗОС — тот же код, что у страхования, но текст про ЗОС.
func TestClassifyRedistributionSaveConflict_ZosZeroBase(t *testing.T) {
	for _, tc := range []struct {
		reason  string
		wantZos bool
	}{
		{calc.ZosZeroBaseReason, true},
		{calc.InsuranceZeroBaseReason, false},
	} {
		code, detail, ok := classifyRedistributionSaveConflict(fmt.Errorf("wrap: %w",
			&calc.InvalidInsuranceAllocationError{ExpectedTotal: 10, Reason: tc.reason}))
		if !ok || code != "INSURANCE_ALLOCATION_INVALID" || strings.Contains(detail, "ЗОС") != tc.wantZos {
			t.Fatalf("%s: code=%q detail=%q ok=%v", tc.reason, code, detail, ok)
		}
	}
}
