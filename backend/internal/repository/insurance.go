package repository

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/calc"
)

// InsuranceRow mirrors public.tender_insurance columns consumed by the
// FinancialIndicators / Admin/Insurance pages.
type InsuranceRow struct {
	JudicialPct    float64 `json:"judicial_pct"`
	TotalPct       float64 `json:"total_pct"`
	AptPriceM2     float64 `json:"apt_price_m2"`
	AptArea        float64 `json:"apt_area"`
	ParkingPriceM2 float64 `json:"parking_price_m2"`
	ParkingArea    float64 `json:"parking_area"`
	StoragePriceM2 float64 `json:"storage_price_m2"`
	StorageArea    float64 `json:"storage_area"`
	// DistributeToRows gates ONLY the per-row insurance spread on the
	// CostRedistribution / Commerce pages (display-only). It does NOT affect the
	// insurance addend in cached_grand_total. Defaults to true (legacy behavior).
	DistributeToRows bool `json:"distribute_to_rows"`
	// ZosAmount — сумма «ЗОС» (Содействие Генподрядчика Заказчику в получении
	// ЗОС), ≥ 0. Входит в cached_grand_total ОДИН раз, как страхование.
	// Указатель: в PUT поле необязательно — nil/null оставляет сохранённое
	// значение (устаревший клиент автосохраняет страховку без ЗОС и не должен
	// её обнулять). Get/Upsert всегда возвращают не-nil.
	ZosAmount *float64 `json:"zos_amount"`
	// ZosDistributeToRows гейтит ТОЛЬКО разнесение ЗОС по строкам (как
	// DistributeToRows у страхования); на итог не влияет. nil в PUT — не менять.
	ZosDistributeToRows *bool `json:"zos_distribute_to_rows"`
}

// InsuranceRepo handles tender_insurance reads + upserts.
type InsuranceRepo struct {
	pool *pgxpool.Pool
}

// NewInsuranceRepo creates an InsuranceRepo.
func NewInsuranceRepo(pool *pgxpool.Pool) *InsuranceRepo {
	return &InsuranceRepo{pool: pool}
}

// Get returns the insurance row for the tender. Returns (nil, nil) when
// no row exists (the page treats this as "all zeros").
func (r *InsuranceRepo) Get(ctx context.Context, tenderID string) (*InsuranceRow, error) {
	var row InsuranceRow
	var zosAmount float64
	var zosDistribute bool
	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE(judicial_pct, 0),
			COALESCE(total_pct, 0),
			COALESCE(apt_price_m2, 0),
			COALESCE(apt_area, 0),
			COALESCE(parking_price_m2, 0),
			COALESCE(parking_area, 0),
			COALESCE(storage_price_m2, 0),
			COALESCE(storage_area, 0),
			COALESCE(distribute_to_rows, true),
			COALESCE(zos_amount, 0),
			COALESCE(zos_distribute_to_rows, true)
		FROM public.tender_insurance
		WHERE tender_id = $1
	`, tenderID).Scan(
		&row.JudicialPct,
		&row.TotalPct,
		&row.AptPriceM2,
		&row.AptArea,
		&row.ParkingPriceM2,
		&row.ParkingArea,
		&row.StoragePriceM2,
		&row.StorageArea,
		&row.DistributeToRows,
		&zosAmount,
		&zosDistribute,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("insuranceRepo.Get: %w", err)
	}
	row.ZosAmount = &zosAmount
	row.ZosDistributeToRows = &zosDistribute
	return &row, nil
}

// Upsert inserts a new row or updates the existing one for the tender.
// Conflict target is tender_id (unique). Returns the persisted row.
//
// Stage 0.1.2.4a — категория A: страхование напрямую входит в
// cached_grand_total, поэтому операция выполняется в ОДНОЙ транзакции:
// валидация конфигурации через calc.CalculateInsuranceTotal (невалидная
// конфигурация → rollback, total не меняется) → upsert →
// RecalculateTenderGrandTotalTx → commit. SQL-триггер больше не обеспечивает
// корректность (grand-total триггеры удалены).
func (r *InsuranceRepo) Upsert(ctx context.Context, tenderID string, in InsuranceRow) (*InsuranceRow, error) {
	// Пользовательская конфигурация валидируется ДО любой записи тем же calc,
	// который считает total (typed error → RFC7807 в handler).
	if _, err := calc.CalculateInsuranceTotal(&calc.InsuranceInput{
		AptPriceM2: in.AptPriceM2, AptArea: in.AptArea,
		ParkingPriceM2: in.ParkingPriceM2, ParkingArea: in.ParkingArea,
		StoragePriceM2: in.StoragePriceM2, StorageArea: in.StorageArea,
		JudicialPct: in.JudicialPct, TotalPct: in.TotalPct,
	}); err != nil {
		return nil, fmt.Errorf("insuranceRepo.Upsert: %w", err)
	}
	// ЗОС (если передана) — конечная и неотрицательная; тот же typed error → 400.
	if in.ZosAmount != nil {
		if math.IsNaN(*in.ZosAmount) || math.IsInf(*in.ZosAmount, 0) {
			return nil, fmt.Errorf("insuranceRepo.Upsert: %w",
				&calc.InvalidInsuranceConfigurationError{Field: "zos_amount", Reason: "non-finite value"})
		}
		if *in.ZosAmount < 0 {
			return nil, fmt.Errorf("insuranceRepo.Upsert: %w",
				&calc.InvalidInsuranceConfigurationError{Field: "zos_amount", Reason: "negative value"})
		}
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("insuranceRepo.Upsert: begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// 0-F2 (category B): insurance affects ONLY the cached grand total, which
	// is recomputed synchronously below — one revision bump + success CAS.
	revision, err := MarkTenderFinancialInputsChangedTx(ctx, tx, tenderID, "insurance_upsert")
	if err != nil {
		return nil, fmt.Errorf("insuranceRepo.Upsert: %w", err)
	}

	var out InsuranceRow
	var zosAmount float64
	var zosDistribute bool
	err = tx.QueryRow(ctx, `
		INSERT INTO public.tender_insurance (
			tender_id,
			judicial_pct, total_pct,
			apt_price_m2, apt_area,
			parking_price_m2, parking_area,
			storage_price_m2, storage_area,
			distribute_to_rows,
			zos_amount, zos_distribute_to_rows
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
			COALESCE($11::numeric, 0), COALESCE($12::boolean, true))
		ON CONFLICT (tender_id) DO UPDATE SET
			judicial_pct = EXCLUDED.judicial_pct,
			total_pct = EXCLUDED.total_pct,
			apt_price_m2 = EXCLUDED.apt_price_m2,
			apt_area = EXCLUDED.apt_area,
			parking_price_m2 = EXCLUDED.parking_price_m2,
			parking_area = EXCLUDED.parking_area,
			storage_price_m2 = EXCLUDED.storage_price_m2,
			storage_area = EXCLUDED.storage_area,
			distribute_to_rows = EXCLUDED.distribute_to_rows,
			-- ЗОС: отсутствующее/null поле не меняет сохранённое значение.
			zos_amount = COALESCE($11::numeric, public.tender_insurance.zos_amount),
			zos_distribute_to_rows = COALESCE($12::boolean, public.tender_insurance.zos_distribute_to_rows)
		RETURNING
			COALESCE(judicial_pct, 0),
			COALESCE(total_pct, 0),
			COALESCE(apt_price_m2, 0),
			COALESCE(apt_area, 0),
			COALESCE(parking_price_m2, 0),
			COALESCE(parking_area, 0),
			COALESCE(storage_price_m2, 0),
			COALESCE(storage_area, 0),
			COALESCE(distribute_to_rows, true),
			COALESCE(zos_amount, 0),
			COALESCE(zos_distribute_to_rows, true)
	`,
		tenderID,
		in.JudicialPct, in.TotalPct,
		in.AptPriceM2, in.AptArea,
		in.ParkingPriceM2, in.ParkingArea,
		in.StoragePriceM2, in.StorageArea,
		in.DistributeToRows,
		in.ZosAmount, in.ZosDistributeToRows,
	).Scan(
		&out.JudicialPct,
		&out.TotalPct,
		&out.AptPriceM2,
		&out.AptArea,
		&out.ParkingPriceM2,
		&out.ParkingArea,
		&out.StoragePriceM2,
		&out.StorageArea,
		&out.DistributeToRows,
		&zosAmount,
		&zosDistribute,
	)
	if err != nil {
		return nil, fmt.Errorf("insuranceRepo.Upsert: %w", err)
	}
	out.ZosAmount = &zosAmount
	out.ZosDistributeToRows = &zosDistribute

	// Синхронный пересчёт итога тендера ДО commit — никакого
	// «insurance commit → async total recalc позже».
	if _, err := RecalculateTenderGrandTotalTx(ctx, tx, tenderID); err != nil {
		return nil, fmt.Errorf("insuranceRepo.Upsert: grand total: %w", err)
	}
	// Полный sync-расчёт для этой ревизии завершён → success CAS в той же tx.
	if err := MarkTenderCalculationSucceededTx(ctx, tx, tenderID, revision); err != nil {
		return nil, fmt.Errorf("insuranceRepo.Upsert: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("insuranceRepo.Upsert: commit: %w", err)
	}
	return &out, nil
}
