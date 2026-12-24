package repository

import (
	"fmt"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/calc"
)

// GET: нераспределимый ЗОС — тот же reason-код, что у страхования, но текст про ЗОС.
func TestClassifyPreparedFailure_ZosZeroBase(t *testing.T) {
	for _, tc := range []struct {
		reason  string
		wantZos bool
	}{
		{calc.ZosZeroBaseReason, true},
		{calc.InsuranceZeroBaseReason, false},
	} {
		reason, message := classifyPreparedFailure(fmt.Errorf("wrap: %w",
			&calc.InvalidInsuranceAllocationError{ExpectedTotal: 10, Reason: tc.reason}))
		if reason != RedistributionReasonInsuranceInvalid || strings.Contains(message, "ЗОС") != tc.wantZos {
			t.Fatalf("%s: reason=%q message=%q", tc.reason, reason, message)
		}
	}
}
