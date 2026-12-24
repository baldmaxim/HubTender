package repository

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/su10/hubtender/backend/internal/calc"
)

// PostgreSQL integration tests for the stage 0.1.2.3b prepared pipeline
// (SaveAuthoritative → Prepared; LoadResults → the SAME calc boundary).
// Reuses newTestPool / HUBTENDER_TEST_DATABASE_URL; SKIPs without a test DB.
//
//	HUBTENDER_TEST_DATABASE_URL='postgres://…/hubtender_test?sslmode=disable' \
//	  go test ./internal/repository/ -run PreparedRedistribution -v
//
// Fixture arithmetic (rdFixture): раб ×1.5, works base→work; insurance 50.
//
//	w1@p1 (qty10×100) → commercial work 1000; w2@p2 (qty5×100) → work 500
//	rules d1→d2 10%: p1 after 900, p2 after 600
//	adjustment transfer 200 p1→p2: p1 700, p2 800
//	rounding (vol p1=?, p2=?): positions have no volume → quantity 1 → identity
//	insurance 50 over rounded base 1500: p1 +23.3(3), p2 +26.6(6)

// ─── A+B+C+D. Save/GET parity: adjustments + insurance + rounding ────────────

func TestPreparedRedistribution_SaveGetParity(t *testing.T) {
	pool := newTestPool(t)
	f := seedRedistributionFixture(t, pool, "prep", nil)
	f.seedTwoItems(t, pool)
	repo := NewRedistributionRepo(pool)

	rules := f.d1toD2Rules()
	rules.PositionAdjustments = []calc.PositionAdjustmentRuleInput{{
		Mode: "transfer", Amount: 200, SourceIDs: []string{f.pos1ID}, TargetIDs: []string{f.pos2ID},
	}}

	out, err := repo.SaveAuthoritative(context.Background(), f.tenderID, f.tacticID, rules, rbActor)
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if out.Prepared == nil {
		t.Fatal("save must return the prepared projection")
	}
	p := out.Prepared
	if p.CalculationSource != "server" || p.PreparedSchemaVersion != 1 {
		t.Fatalf("prepared markers wrong: %+v", p)
	}

	// §22B — position adjustments applied server-side (client sent only rules).
	rowByID := map[string]calc.PreparedPositionRow{}
	for _, r := range p.Rows {
		rowByID[r.PositionID] = r
	}
	p1, p2 := rowByID[f.pos1ID], rowByID[f.pos2ID]
	if p1.WorkCostAfterCategory != 900 || p2.WorkCostAfterCategory != 600 {
		t.Fatalf("category stage wrong: %v / %v", p1.WorkCostAfterCategory, p2.WorkCostAfterCategory)
	}
	if p1.WorkCostAfterAdjustment != 700 || p2.WorkCostAfterAdjustment != 800 {
		t.Fatalf("adjustment stage wrong: %v / %v", p1.WorkCostAfterAdjustment, p2.WorkCostAfterAdjustment)
	}
	// §22C — insurance from the DB (50), allocated proportionally on the server.
	if p.Summary.InsuranceTotal != 50 {
		t.Fatalf("insurance_total = %v, want 50 (from tender_insurance)", p.Summary.InsuranceTotal)
	}
	if !p.Summary.IsInsuranceFullyAllocated {
		t.Fatalf("insurance not fully allocated: %+v", p.Summary)
	}
	if p.Summary.FinalWorkTotal != 1550 { // 1500 works + 50 insurance
		t.Fatalf("final_work_total = %v, want 1550", p.Summary.FinalWorkTotal)
	}

	// §22A/D — a subsequent GET rebuilds the IDENTICAL prepared projection
	// through the same calc boundary; repeat GET is deterministic.
	load1, err := repo.LoadResults(context.Background(), f.tenderID, f.tacticID)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if load1.Status != RedistributionStatusCalculated || load1.Prepared == nil {
		t.Fatalf("status/prepared = %q/%v", load1.Status, load1.Prepared != nil)
	}
	saveJSON, _ := json.Marshal(out.Prepared)
	get1JSON, _ := json.Marshal(load1.Prepared)
	if string(saveJSON) != string(get1JSON) {
		t.Fatalf("save/GET prepared diverged:\nsave: %s\nget:  %s", saveJSON, get1JSON)
	}
	load2, err := repo.LoadResults(context.Background(), f.tenderID, f.tacticID)
	if err != nil {
		t.Fatalf("second load failed: %v", err)
	}
	get2JSON, _ := json.Marshal(load2.Prepared)
	if string(get1JSON) != string(get2JSON) {
		t.Fatal("repeat GET is not deterministic")
	}

	// §22H — the response carries everything consumers need (no client math).
	if p1.InsuranceAmount <= 0 || p1.FinalWorkCost != p1.WorkCostRounded+p1.InsuranceAmount {
		t.Fatalf("consumer contract broken: %+v", p1)
	}
	if p1.WorkName == "" || p1.PositionNumber == 0 {
		t.Fatalf("display metadata missing: %+v", p1)
	}
}

// ─── F. Atomic failure: a prepared error after category calc changes NOTHING ─

func TestPreparedRedistribution_InvalidInsuranceRollsBackEverything(t *testing.T) {
	pool := newTestPool(t)
	f := seedRedistributionFixture(t, pool, "prep-ins", nil)
	f.seedTwoItems(t, pool)
	repo := NewRedistributionRepo(pool)

	// First: a valid save so an OLD snapshot exists.
	if _, err := repo.SaveAuthoritative(context.Background(), f.tenderID, f.tacticID, f.d1toD2Rules(), rbActor); err != nil {
		t.Fatalf("initial save: %v", err)
	}
	before := readRdRows(t, pool, f.tenderID, f.tacticID)

	// Corrupt the insurance row → the prepared stage fails AFTER category calc.
	if _, err := pool.Exec(context.Background(),
		`UPDATE public.tender_insurance SET judicial_pct = -5 WHERE tender_id = $1::uuid`, f.tenderID); err != nil {
		t.Fatalf("corrupt insurance: %v", err)
	}

	rules := f.d1toD2Rules()
	rules.Deductions[0].Percentage = 20 // a DIFFERENT save attempt
	_, err := repo.SaveAuthoritative(context.Background(), f.tenderID, f.tacticID, rules, rbActor)
	var insErr *calc.InvalidInsuranceConfigurationError
	if !errors.As(err, &insErr) {
		t.Fatalf("want InvalidInsuranceConfigurationError, got %v", err)
	}

	// The OLD snapshot is untouched (10% values, not 20%).
	after := readRdRows(t, pool, f.tenderID, f.tacticID)
	if len(after) != len(before) {
		t.Fatalf("snapshot size changed: %d → %d", len(before), len(after))
	}
	for id, b := range before {
		a := after[id]
		if a.ded != b.ded || a.add != b.add || a.final != b.final {
			t.Fatalf("snapshot row %s changed after failed save: %+v → %+v", id, b, a)
		}
	}
	// GET degrades honestly: the calculated snapshot can no longer build a
	// prepared projection → requires_recalculation, no broken money served.
	load, err := repo.LoadResults(context.Background(), f.tenderID, f.tacticID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if load.Status != RedistributionStatusRequiresRecalculation || load.Prepared != nil {
		t.Fatalf("status/prepared = %q/%v, want requires_recalculation/nil", load.Status, load.Prepared != nil)
	}
}

// ─── G. Legacy snapshot: no prepared rows ────────────────────────────────────

func TestPreparedRedistribution_LegacySnapshotHasNoPrepared(t *testing.T) {
	pool := newTestPool(t)
	f := seedRedistributionFixture(t, pool, "prep-legacy", nil)
	f.seedTwoItems(t, pool)

	if _, err := pool.Exec(context.Background(), `
		INSERT INTO public.cost_redistribution_results
		  (tender_id, markup_tactic_id, boq_item_id, original_work_cost,
		   deducted_amount, added_amount, final_work_cost, redistribution_rules)
		VALUES ($1::uuid,$2::uuid,$3::uuid, 777, 1, 2, 778,
		        '{"deductions":[],"targets":[]}'::jsonb)`,
		f.tenderID, f.tacticID, f.item1ID); err != nil {
		t.Fatalf("seed legacy row: %v", err)
	}

	repo := NewRedistributionRepo(pool)
	load, err := repo.LoadResults(context.Background(), f.tenderID, f.tacticID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if load.Status != RedistributionStatusRequiresRecalculation {
		t.Fatalf("status = %q", load.Status)
	}
	if load.Prepared != nil {
		t.Fatal("legacy snapshot must not produce authoritative prepared rows")
	}
}

// ─── not_configured: no snapshot at all ──────────────────────────────────────

func TestPreparedRedistribution_NotConfigured(t *testing.T) {
	pool := newTestPool(t)
	f := seedRedistributionFixture(t, pool, "prep-none", nil)
	f.seedTwoItems(t, pool)

	repo := NewRedistributionRepo(pool)
	load, err := repo.LoadResults(context.Background(), f.tenderID, f.tacticID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if load.Status != RedistributionStatusNotConfigured || load.Prepared != nil || len(load.Results) != 0 {
		t.Fatalf("want not_configured/empty, got %q (%d rows)", load.Status, len(load.Results))
	}
}

// ─── Regression (merge c11af3a/c50fb65): distribute_to_rows=false гейтит
// ТОЛЬКО per-row разнос страхования в server prepared-пайплайне. ─────────────

func TestPreparedRedistribution_DistributeToRowsOffSkipsInsurance(t *testing.T) {
	pool := newTestPool(t)
	f := seedRedistributionFixture(t, pool, "insoff", nil)
	f.seedTwoItems(t, pool)
	if _, err := pool.Exec(context.Background(),
		`UPDATE public.tender_insurance SET distribute_to_rows = false WHERE tender_id = $1::uuid`,
		f.tenderID); err != nil {
		t.Fatalf("set distribute_to_rows=false: %v", err)
	}

	repo := NewRedistributionRepo(pool)
	out, err := repo.SaveAuthoritative(context.Background(), f.tenderID, f.tacticID, f.d1toD2Rules(), rbActor)
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if out.Prepared == nil {
		t.Fatal("save must return the prepared projection")
	}
	p := out.Prepared
	// Флаг выключен ⇒ страхование НЕ разносится: сумма 0, строки без надбавки.
	if p.Summary.InsuranceTotal != 0 {
		t.Fatalf("insurance_total = %v, want 0 (distribute_to_rows=false)", p.Summary.InsuranceTotal)
	}
	for _, row := range p.Rows {
		if row.InsuranceAmount != 0 {
			t.Fatalf("row %s insurance_amount = %v, want 0", row.PositionID, row.InsuranceAmount)
		}
		if row.FinalWorkCost != row.WorkCostRounded {
			t.Fatalf("row %s final=%v != rounded=%v (страховая надбавка при выключенном флаге)",
				row.PositionID, row.FinalWorkCost, row.WorkCostRounded)
		}
	}
}

// ─── ЗОС: флаги страхования и ЗОС независимы ─────────────────────────────────

func TestPreparedRedistribution_InsuranceAndZosFlags(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	cases := []struct {
		tag                string
		insRows, zosRows   bool
		wantIns, wantZos   float64
		wantIns1, wantZos1 float64 // доли p1: база 900 из 1500
	}{
		{"zos-on-on", true, true, 50, 30, 30, 18},
		{"zos-on-off", true, false, 50, 0, 30, 0},
		{"zos-off-on", false, true, 0, 30, 0, 18},
		{"zos-off-off", false, false, 0, 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.tag, func(t *testing.T) {
			f := seedRedistributionFixture(t, pool, tc.tag, nil)
			f.seedTwoItems(t, pool)
			if _, err := pool.Exec(ctx, `
				UPDATE public.tender_insurance
				SET zos_amount = 30, distribute_to_rows = $2, zos_distribute_to_rows = $3
				WHERE tender_id = $1::uuid`, f.tenderID, tc.insRows, tc.zosRows); err != nil {
				t.Fatalf("set flags: %v", err)
			}

			repo := NewRedistributionRepo(pool)
			out, err := repo.SaveAuthoritative(ctx, f.tenderID, f.tacticID, f.d1toD2Rules(), rbActor)
			if err != nil {
				t.Fatalf("save failed: %v", err)
			}
			p := out.Prepared
			if p == nil {
				t.Fatal("save must return the prepared projection")
			}
			s := p.Summary
			if s.InsuranceTotal != tc.wantIns || s.ZosTotal != tc.wantZos || !s.IsZosFullyAllocated {
				t.Fatalf("totals wrong: %+v", s)
			}
			if math.Abs(s.ZosAllocated-tc.wantZos) > 1e-9 ||
				math.Abs(s.FinalWorkTotal-(1500+tc.wantIns+tc.wantZos)) > 1e-9 {
				t.Fatalf("allocation wrong: %+v", s)
			}
			for _, r := range p.Rows {
				if r.PositionID != f.pos1ID {
					continue
				}
				if r.WorkCostRounded != 900 ||
					math.Abs(r.InsuranceAmount-tc.wantIns1) > 1e-9 ||
					math.Abs(r.ZosAmount-tc.wantZos1) > 1e-9 ||
					math.Abs(r.FinalWorkCost-(900+tc.wantIns1+tc.wantZos1)) > 1e-9 {
					t.Fatalf("p1 row wrong: %+v", r)
				}
			}

			load, err := repo.LoadResults(ctx, f.tenderID, f.tacticID)
			if err != nil || load.Prepared == nil {
				t.Fatalf("load: %v", err)
			}
			saveJSON, _ := json.Marshal(p)
			getJSON, _ := json.Marshal(load.Prepared)
			if string(saveJSON) != string(getJSON) {
				t.Fatalf("save/GET diverged:\nsave: %s\nget:  %s", saveJSON, getJSON)
			}
		})
	}
}

// ─── Regression: ДОП-позиция с дробным position_number ───────────────────────
//
// public.client_positions.position_number is numeric and CreateAdditionalPosition
// deliberately assigns a decimal suffix (2.1) to a ДОП row. loadPreparedPositions
// used to scan that column into a Go int, which pgx rejects
// ("cannot convert 2.1 to integer") — the whole SaveAuthoritative rolled back and
// the handler answered a bare 500. Every tender with at least one ДОП position
// was affected.
func TestPreparedRedistribution_FractionalPositionNumber(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	f := seedRedistributionFixture(t, pool, "prepfrac", nil)
	f.seedTwoItems(t, pool)

	var dopID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO public.client_positions
		  (tender_id, position_number, work_name, is_additional, parent_position_id)
		VALUES ($1::uuid, 2.1, 'itest-rd-dop', true, $2::uuid)
		RETURNING id::text`, f.tenderID, f.pos2ID).Scan(&dopID); err != nil {
		t.Fatalf("seed ДОП position: %v", err)
	}
	f.addRdItem(t, pool, dopID, f.detail2ID, "RUB", 2, 50)

	repo := NewRedistributionRepo(pool)
	out, err := repo.SaveAuthoritative(ctx, f.tenderID, f.tacticID, f.d1toD2Rules(), rbActor)
	if err != nil {
		t.Fatalf("save with a fractional position_number failed: %v", err)
	}
	if out.Prepared == nil {
		t.Fatal("save must return the prepared projection")
	}

	var dopRow *calc.PreparedPositionRow
	for i := range out.Prepared.Rows {
		if out.Prepared.Rows[i].PositionID == dopID {
			dopRow = &out.Prepared.Rows[i]
		}
	}
	if dopRow == nil {
		t.Fatal("ДОП position is missing from the prepared projection")
	}
	// The decimal suffix must survive the round-trip — truncating it to 2 would
	// collide with the parent row's number in the UI and the Excel export.
	if dopRow.PositionNumber != 2.1 {
		t.Fatalf("position_number = %v, want 2.1 (не усечён до int)", dopRow.PositionNumber)
	}

	// GET must rebuild the same projection through the same calc boundary.
	loaded, err := repo.LoadResults(ctx, f.tenderID, f.tacticID)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if loaded.Status != RedistributionStatusCalculated {
		t.Fatalf("status = %s (reason %s), want calculated", loaded.Status, loaded.Reason)
	}
	if loaded.Prepared == nil {
		t.Fatal("calculated snapshot must carry the prepared projection")
	}
}
