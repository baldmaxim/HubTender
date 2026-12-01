package repository

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/su10/hubtender/backend/internal/calc"
)

// PostgreSQL integration tests for «ЗОС» (tender_insurance.zos_amount): сумма
// входит в cached_grand_total ровно один раз, необязательна в PUT (nil — не
// менять), копируется при клоне и переносе версии.
//
//	HUBTENDER_TEST_DATABASE_URL='postgres://…/hubtender_test?sslmode=disable' \
//	  go test ./internal/repository/ -run Zos -v

func zosPtr(v float64) *float64 { return &v }
func zosBoolPtr(v bool) *bool   { return &v }

func nearly(a, b float64) bool { return math.Abs(a-b) < 0.005 }

func TestCachedGrandTotal_ZosIncludedOnce(t *testing.T) {
	pool := newTestPool(t)
	f := seedCachedGrandTotalFixture(t, pool, "zos1")
	runHelper(t, pool, f.tenderID) // Σ commercial = 1000

	repo := NewInsuranceRepo(pool)
	// страхование (10×10)×50%×100% = 50, ЗОС 123.45 → 1000 + 50 + 123.45.
	out, err := repo.Upsert(context.Background(), f.tenderID, InsuranceRow{
		JudicialPct: 50, TotalPct: 100, AptPriceM2: 10, AptArea: 10,
		ZosAmount: zosPtr(123.45), ZosDistributeToRows: zosBoolPtr(false),
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if out.ZosAmount == nil || *out.ZosAmount != 123.45 || out.ZosDistributeToRows == nil || *out.ZosDistributeToRows {
		t.Fatalf("returned ZOS = %v / %v, want 123.45 / false", out.ZosAmount, out.ZosDistributeToRows)
	}
	if got := readCachedTotal(t, pool, f.tenderID); !nearly(got, 1173.45) {
		t.Fatalf("total = %v, want 1173.45 (commercial + insurance + ZOS once)", got)
	}
	// Флаг разнесения на итог не влияет.
	if _, err := repo.Upsert(context.Background(), f.tenderID, InsuranceRow{
		JudicialPct: 50, TotalPct: 100, AptPriceM2: 10, AptArea: 10,
		ZosAmount: zosPtr(123.45), ZosDistributeToRows: zosBoolPtr(true),
		DistributeToRows: false,
	}); err != nil {
		t.Fatalf("upsert flags: %v", err)
	}
	if got := readCachedTotal(t, pool, f.tenderID); !nearly(got, 1173.45) {
		t.Fatalf("total with flags toggled = %v, want 1173.45", got)
	}
	// Get возвращает ЗОС.
	row, err := repo.Get(context.Background(), f.tenderID)
	if err != nil || row == nil || row.ZosAmount == nil || *row.ZosAmount != 123.45 {
		t.Fatalf("get: %+v %v", row, err)
	}
	// ЗОС → 0: итог возвращается к 1050.
	if _, err := repo.Upsert(context.Background(), f.tenderID, InsuranceRow{
		JudicialPct: 50, TotalPct: 100, AptPriceM2: 10, AptArea: 10,
		ZosAmount: zosPtr(0),
	}); err != nil {
		t.Fatalf("upsert zero: %v", err)
	}
	if got := readCachedTotal(t, pool, f.tenderID); !nearly(got, 1050) {
		t.Fatalf("total after ZOS=0 = %v, want 1050", got)
	}
}

func TestCachedGrandTotal_ZosInvalidRejected(t *testing.T) {
	pool := newTestPool(t)
	f := seedCachedGrandTotalFixture(t, pool, "zos2")
	repo := NewInsuranceRepo(pool)
	if _, err := repo.Upsert(context.Background(), f.tenderID, InsuranceRow{ZosAmount: zosPtr(500)}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	before := readCachedTotal(t, pool, f.tenderID)

	for name, v := range map[string]float64{"negative": -1, "NaN": math.NaN(), "Inf": math.Inf(1)} {
		_, err := repo.Upsert(context.Background(), f.tenderID, InsuranceRow{ZosAmount: zosPtr(v)})
		var insErr *calc.InvalidInsuranceConfigurationError
		if !errors.As(err, &insErr) || insErr.Field != "zos_amount" {
			t.Fatalf("%s: want InvalidInsuranceConfigurationError{zos_amount}, got %v", name, err)
		}
	}
	if got := readCachedTotal(t, pool, f.tenderID); got != before {
		t.Fatalf("total changed after rejected ZOS: %v -> %v", before, got)
	}
}

// PUT без полей ЗОС (устаревший клиент) не обнуляет сохранённые значения.
func TestCachedGrandTotal_ZosNilKeepsStored(t *testing.T) {
	pool := newTestPool(t)
	f := seedCachedGrandTotalFixture(t, pool, "zos3")
	repo := NewInsuranceRepo(pool)
	ctx := context.Background()

	// INSERT без ЗОС → 0 / true.
	out, err := repo.Upsert(ctx, f.tenderID, InsuranceRow{JudicialPct: 50, TotalPct: 100, AptPriceM2: 10, AptArea: 10})
	if err != nil {
		t.Fatalf("insert without ZOS: %v", err)
	}
	if out.ZosAmount == nil || *out.ZosAmount != 0 || out.ZosDistributeToRows == nil || !*out.ZosDistributeToRows {
		t.Fatalf("defaults = %v / %v, want 0 / true", out.ZosAmount, out.ZosDistributeToRows)
	}

	if _, err := repo.Upsert(ctx, f.tenderID, InsuranceRow{
		JudicialPct: 50, TotalPct: 100, AptPriceM2: 10, AptArea: 10,
		ZosAmount: zosPtr(250), ZosDistributeToRows: zosBoolPtr(false),
	}); err != nil {
		t.Fatalf("set ZOS: %v", err)
	}
	// Автосейв старого клиента: страховка меняется, ЗОС-поля nil.
	out, err = repo.Upsert(ctx, f.tenderID, InsuranceRow{JudicialPct: 100, TotalPct: 100, AptPriceM2: 10, AptArea: 10})
	if err != nil {
		t.Fatalf("upsert without ZOS: %v", err)
	}
	if out.ZosAmount == nil || *out.ZosAmount != 250 || out.ZosDistributeToRows == nil || *out.ZosDistributeToRows {
		t.Fatalf("ZOS after nil-PUT = %v / %v, want 250 / false", out.ZosAmount, out.ZosDistributeToRows)
	}
	// Страхование 100 + ЗОС 250 + коммерция 1000.
	if got := readCachedTotal(t, pool, f.tenderID); !nearly(got, 1350) {
		t.Fatalf("total = %v, want 1350 (ZOS kept)", got)
	}
	row, err := repo.Get(ctx, f.tenderID)
	if err != nil || row == nil || row.ZosAmount == nil || *row.ZosAmount != 250 {
		t.Fatalf("get after nil-PUT: %+v %v", row, err)
	}
}

// Перенос версии копирует ЗОС и включает её в итог целевого тендера.
func TestExecuteVersionTransfer_CopiesZos(t *testing.T) {
	pool := newTestPool(t)
	f := seedTransferSource(t, pool, "zos", nil)
	f.seedFullBoq(t, pool, calc.CurrencyRUB)
	if _, err := pool.Exec(context.Background(),
		`UPDATE public.tender_insurance SET zos_amount = 321.5, zos_distribute_to_rows = false
		 WHERE tender_id = $1::uuid`, f.srcTenderID); err != nil {
		t.Fatalf("set source ZOS: %v", err)
	}
	if _, err := NewTransferRepo(pool).ExecuteVersionTransfer(context.Background(), f.transferInput()); err != nil {
		t.Fatalf("transfer failed: %v", err)
	}
	newID := newVersionID(t, pool, f)
	if newID == "" {
		t.Fatal("no new version")
	}
	var amount float64
	var distribute bool
	if err := pool.QueryRow(context.Background(),
		`SELECT zos_amount, zos_distribute_to_rows FROM public.tender_insurance WHERE tender_id = $1::uuid`,
		newID).Scan(&amount, &distribute); err != nil {
		t.Fatalf("read target ZOS: %v", err)
	}
	if amount != 321.5 || distribute {
		t.Fatalf("target ZOS = %v / %v, want 321.5 / false", amount, distribute)
	}
	if got, want := grandTotal(t, pool, newID), 4890+tInsurance+321.5; !nearly(got, want) {
		t.Fatalf("cached_grand_total = %v, want %v (Σcommercial + insurance + ZOS)", got, want)
	}
}

// Клон новой версии копирует ЗОС (clone_tender_as_new_version).
func TestCloneVersionCopiesZos(t *testing.T) {
	pool := newTestPool(t)
	f := seedTransferSource(t, pool, "clonezos", nil)
	f.seedFullBoq(t, pool, calc.CurrencyRUB)
	if _, err := pool.Exec(context.Background(),
		`UPDATE public.tender_insurance SET zos_amount = 77.25, zos_distribute_to_rows = false
		 WHERE tender_id = $1::uuid`, f.srcTenderID); err != nil {
		t.Fatalf("set source ZOS: %v", err)
	}
	res, err := NewCloneRepo(pool).CloneTender(context.Background(), f.srcTenderID)
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	var amount float64
	var distribute bool
	if err := pool.QueryRow(context.Background(),
		`SELECT zos_amount, zos_distribute_to_rows FROM public.tender_insurance WHERE tender_id = $1::uuid`,
		res.TenderID).Scan(&amount, &distribute); err != nil {
		t.Fatalf("read clone ZOS: %v", err)
	}
	if amount != 77.25 || distribute {
		t.Fatalf("clone ZOS = %v / %v, want 77.25 / false", amount, distribute)
	}
	// Клон копирует материализованную коммерцию как есть: итог = Σ коммерции
	// клона + страхование + ЗОС (ровно один раз).
	var sumCommercial float64
	if err := pool.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(COALESCE(total_commercial_material_cost,0)
		                   + COALESCE(total_commercial_work_cost,0)),0)
		 FROM public.boq_items WHERE tender_id = $1::uuid`, res.TenderID).Scan(&sumCommercial); err != nil {
		t.Fatalf("sum commercial: %v", err)
	}
	if got, want := grandTotal(t, pool, res.TenderID), sumCommercial+tInsurance+77.25; !nearly(got, want) {
		t.Fatalf("clone cached_grand_total = %v, want %v (Σcommercial + insurance + ZOS)", got, want)
	}
}
