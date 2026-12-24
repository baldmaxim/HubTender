package calc

import (
	"errors"
	"math"
	"testing"
)

// ЗОС в prepared-пайплайне: разносится по той же базе, что и страхование,
// независимо от него.

func TestPreparedZos_ConservedAndIndependentOfInsurance(t *testing.T) {
	const zos = 12345.67
	for seed := uint64(1); seed <= 20; seed++ {
		in := propInput(seed*131, 8)
		in.Insurance = &InsuranceInput{AptPriceM2: 100, AptArea: 10, JudicialPct: 50, TotalPct: 100} // 500
		plain, err := BuildPreparedRedistribution(in)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		in.ZosTotal = zos
		out, err := BuildPreparedRedistribution(in)
		if err != nil {
			t.Fatalf("seed %d zos: %v", seed, err)
		}
		sum := 0.0
		for i, r := range out.Rows {
			p := plain.Rows[i]
			// Без ЗОС итог строки — ровно «округлённые работы + страхование».
			if p.ZosAmount != 0 || p.FinalWorkCost != p.WorkCostRounded+p.InsuranceAmount {
				t.Fatalf("seed %d: zero ZOS changed the row: %+v", seed, p)
			}
			// ЗОС не трогает ни базу, ни долю страхования (и наоборот).
			if r.WorkCostRounded != p.WorkCostRounded || r.InsuranceAmount != p.InsuranceAmount {
				t.Fatalf("seed %d: ZOS changed insurance/base: %+v vs %+v", seed, r, p)
			}
			want := zos * r.WorkCostRounded / out.Summary.WorkTotalRoundedPreInsur
			if !nearEps(r.ZosAmount, want) {
				t.Fatalf("seed %d: zos share = %v, want %v", seed, r.ZosAmount, want)
			}
			if r.FinalWorkCost != r.WorkCostRounded+r.InsuranceAmount+r.ZosAmount ||
				r.FinalPositionTotal != r.RoundedMaterialCost+r.FinalWorkCost ||
				r.FinalWorkUnitPrice != r.FinalWorkCost/r.Quantity {
				t.Fatalf("seed %d: row identities broken: %+v", seed, r)
			}
			sum += r.ZosAmount
		}
		s := out.Summary
		if !nearEps(sum, zos) || !nearEps(s.ZosAllocated, zos) || s.ZosTotal != zos || !s.IsZosFullyAllocated {
			t.Fatalf("seed %d: ZOS not conserved: sum=%v summary=%+v", seed, sum, s)
		}
		if !nearEps(s.FinalWorkTotal, plain.Summary.FinalWorkTotal+zos) ||
			!nearEps(s.FinalTotal, plain.Summary.FinalTotal+zos) {
			t.Fatalf("seed %d: totals do not include ZOS: %+v", seed, s)
		}
	}
}

func TestPreparedZos_ZeroBase(t *testing.T) {
	in := additionalInput(true, false, 0)
	in.BoqItems[0].TotalCommercialWorkCost = 0
	in.CategoryResults[0] = RedistributionResult{BoqItemID: "b1"}
	in.ZosTotal = 10

	out, err := BuildPreparedRedistribution(in)
	var allocErr *InvalidInsuranceAllocationError
	if !errors.As(err, &allocErr) || allocErr.Reason != ZosZeroBaseReason || out != nil {
		t.Fatalf("want InvalidInsuranceAllocationError(%s), got %v", ZosZeroBaseReason, err)
	}
	if allocErr.ExpectedTotal != 10 || allocErr.AllocatedTotal != 0 {
		t.Fatalf("error fields wrong: %+v", allocErr)
	}
}

func TestPreparedZos_InvalidAmount(t *testing.T) {
	for _, v := range []float64{-1, math.NaN(), math.Inf(1)} {
		in := propInput(11, 3)
		in.ZosTotal = v
		_, err := BuildPreparedRedistribution(in)
		var confErr *InvalidInsuranceConfigurationError
		if !errors.As(err, &confErr) || confErr.Field != "zos_amount" {
			t.Fatalf("zos %v: want typed config error, got %v", v, err)
		}
	}
}
