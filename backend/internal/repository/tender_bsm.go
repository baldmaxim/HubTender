package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/calc"
)

// БСМ (базовая стоимость материалов) по тендеру — public.tender_bsm_items.
// Строки изначально отсутствуют: их добавляют «Обновить из расчёта» (по выбранной
// затрате, только группы дороже порога), импорт из Excel и ручное добавление.
// Чистые функции (services.BuildTenderBsmSeed, services.PlanTenderBsmImport)
// передаются в репозиторий аргументом: чтение данных, план и запись должны идти в
// ОДНОЙ транзакции под advisory-локом тендера, а services импортирует repository,
// не наоборот.

var (
	// ErrTenderBsmTenderNotFound — тендера нет (404).
	ErrTenderBsmTenderNotFound = errors.New("tender not found")
	// ErrTenderBsmItemNotFound — строки нет, она удалена или чужого тендера (404).
	ErrTenderBsmItemNotFound = errors.New("bsm item not found")
	// ErrTenderBsmCostNotFound — указанной затраты нет (400).
	ErrTenderBsmCostNotFound = errors.New("detail cost category not found")
	// ErrTenderBsmKPFileNotInTender — файла КП нет или он принадлежит другому тендеру (400).
	ErrTenderBsmKPFileNotInTender = errors.New("kp file does not belong to tender")
)

// Имена FK, по которым различаем причину нарушения 23503 при вставке строки.
const (
	bsmFKTender = "tender_bsm_items_tender_id_fkey"
	bsmFKCost   = "tender_bsm_items_detail_cost_category_id_fkey"
	bsmFKKPFile = "tender_bsm_items_kp_file_id_fkey"
)

// TenderBsmMinGroupSum — порог, ₽: НОВАЯ группа расчёта добавляется в БСМ, только
// если round(количество × цена, 2) строго больше него.
const TenderBsmMinGroupSum = 1_000_000

// TenderBsmGroupAboveMinSum — сумма группы (количество × цена, до копеек) строго
// больше TenderBsmMinGroupSum.
func TenderBsmGroupAboveMinSum(quantity, pricePerUnit float64) bool {
	return math.Round(quantity*pricePerUnit*100)/100 > TenderBsmMinGroupSum
}

// TenderBsmRefreshScope — затрата, из которой подтягивается расчёт. Заполнено
// ровно одно поле: детализация главнее категории.
type TenderBsmRefreshScope struct {
	CostCategoryID       *string
	DetailCostCategoryID *string
}

// TenderBsmSourceRow — материал расчёта (строка boq_items) для посева.
type TenderBsmSourceRow struct {
	MaterialNameID         *string
	DetailCostCategoryID   *string
	MaterialType           *string
	Unit                   string
	Name                   string
	Quantity               *float64
	UnitRate               *float64
	CurrencyType           *string
	DeliveryPriceType      *string
	DeliveryAmount         *float64
	ConsumptionCoefficient *float64
	HasParent              bool
	TotalAmount            *float64
	QuoteLink              *string
}

// TenderBsmSeedGroup — группа материалов расчёта = одна посеянная строка БСМ.
type TenderBsmSeedGroup struct {
	SeedKey              string
	MaterialNameID       *string
	DetailCostCategoryID *string
	MaterialType         *string
	Name                 string
	UnitCode             string
	Quantity             float64
	PricePerUnit         float64
	QuoteLink            *string
	UsageCount           int
}

// TenderBsmSeedBuilder группирует материалы расчёта в строки БСМ.
type TenderBsmSeedBuilder func(rows []TenderBsmSourceRow, rates calc.CurrencyRates) []TenderBsmSeedGroup

// TenderBsmItem — строка БСМ в виде, который отдаёт API.
type TenderBsmItem struct {
	ID                     string    `json:"id"`
	TenderID               string    `json:"tender_id"`
	IsManual               bool      `json:"is_manual"`
	MaterialNameID         *string   `json:"material_name_id"`
	DetailCostCategoryID   *string   `json:"detail_cost_category_id"`
	CostCategoryName       *string   `json:"cost_category_name"`
	DetailCostCategoryName *string   `json:"detail_cost_category_name"`
	Location               *string   `json:"location"`
	CategoryOrder          *int      `json:"category_order"`
	MaterialType           *string   `json:"material_type"`
	Name                   string    `json:"name"`
	UnitCode               string    `json:"unit_code"`
	Quantity               *float64  `json:"quantity"`
	PricePerUnit           float64   `json:"price_per_unit"`
	QuoteLink              *string   `json:"quote_link"`
	KPFileID               *string   `json:"kp_file_id"`
	KPFileName             *string   `json:"kp_file_name"`
	UsageCount             int       `json:"usage_count"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// TenderBsmRefreshResult — итог «Обновить из расчёта».
type TenderBsmRefreshResult struct {
	Items    []TenderBsmItem `json:"items"`
	Added    int             `json:"added"`
	Updated  int             `json:"updated"`
	Obsolete int             `json:"obsolete"`
	// Duplicates — новые группы выше порога, отброшенные как дубли (то же
	// наименование и цена, что у уже существующей строки или другой новой группы).
	Duplicates int `json:"duplicates"`
	// LinksFilled — существующие строки, получившие ссылку на КП из расчёта.
	LinksFilled int `json:"links_filled"`
}

// TenderBsmLinkFill — ссылка на КП из расчёта для строки БСМ, у которой ссылки нет.
type TenderBsmLinkFill struct {
	ID        string
	QuoteLink string
}

// TenderBsmImportRow — проверенная строка файла импорта (единица и ссылка могут быть пустыми).
type TenderBsmImportRow struct {
	Name         string
	UnitCode     string
	PricePerUnit float64
	QuoteLink    *string
	// CostIDs — затрата из файла: подходящие детализации в порядке предпочтения;
	// пусто — затраты в файле нет.
	CostIDs []string
}

// TenderBsmVisibleRow — видимая строка БСМ тендера, с которой сопоставляется импорт.
type TenderBsmVisibleRow struct {
	ID                   string
	Name                 string
	UnitCode             string
	PricePerUnit         float64
	QuoteLink            *string
	DetailCostCategoryID *string
	SeedKey              *string // nil у ручных строк
}

// TenderBsmImportUpdate — правка существующей строки; nil-поле не меняется.
type TenderBsmImportUpdate struct {
	ID                   string
	PricePerUnit         *float64
	UnitCode             *string
	QuoteLink            *string
	DetailCostCategoryID *string
}

// TenderBsmImportPlan — что сделать при импорте и счётчики для ответа.
type TenderBsmImportPlan struct {
	Updates    []TenderBsmImportUpdate
	Inserts    []TenderBsmImportRow
	Added      int
	Updated    int
	Unchanged  int
	Skipped    int
	Duplicates int
}

// TenderBsmImportPlanner строит план импорта по видимым строкам и строкам файла.
type TenderBsmImportPlanner func(existing []TenderBsmVisibleRow, rows []TenderBsmImportRow) TenderBsmImportPlan

// TenderBsmRefreshPlanner отбирает группы расчёта для записи: существующие ключи
// (existingKeys — seed_key всех строк тендера, включая удалённые) проходят как
// есть, новые — после порога и дедупликации по видимым строкам. Возвращает
// отобранные группы, число отброшенных дублей и ссылки на КП для видимых строк
// без ссылки.
type TenderBsmRefreshPlanner func(groups []TenderBsmSeedGroup, existingKeys map[string]struct{}, visible []TenderBsmVisibleRow) ([]TenderBsmSeedGroup, int, []TenderBsmLinkFill)

// TenderBsmImportResult — итог импорта: весь видимый список и счётчики.
type TenderBsmImportResult struct {
	Items      []TenderBsmItem `json:"items"`
	Added      int             `json:"added"`
	Updated    int             `json:"updated"`
	Unchanged  int             `json:"unchanged"`
	Skipped    int             `json:"skipped"`
	Duplicates int             `json:"duplicates"`
}

// TenderBsmCreate — проверенные данные ручной строки.
type TenderBsmCreate struct {
	Name                 string
	UnitCode             string
	PricePerUnit         float64
	QuoteLink            *string
	DetailCostCategoryID *string
}

// TenderBsmUpdate — проверенная частичная правка; nil-поле не меняется.
type TenderBsmUpdate struct {
	Name         *string
	UnitCode     *string
	PricePerUnit *float64
	// SetQuoteLink — ссылка передана; QuoteLink nil при этом очищает её.
	SetQuoteLink bool
	QuoteLink    *string
	// SetKPFileID — привязка к файлу КП передана; KPFileID nil при этом снимает привязку.
	SetKPFileID bool
	KPFileID    *string
	// SetDetailCostCategoryID — затрата передана; DetailCostCategoryID nil при этом снимает её.
	// seed_key не меняется: по нему строка продолжает освежаться из расчёта.
	SetDetailCostCategoryID bool
	DetailCostCategoryID    *string
}

// TenderBsmRepo — чтение/запись tender_bsm_items.
type TenderBsmRepo struct {
	pool *pgxpool.Pool
}

// NewTenderBsmRepo creates a TenderBsmRepo.
func NewTenderBsmRepo(pool *pgxpool.Pool) *TenderBsmRepo {
	return &TenderBsmRepo{pool: pool}
}

// bsmQuerier — общее для pgx.Tx и пула.
type bsmQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// begin открывает транзакцию и берёт advisory-лок тендера: посев, обновление и
// правки строк одного тендера не гонятся друг с другом (в том числе между
// инстансами бэкенда).
func (r *TenderBsmRepo) begin(ctx context.Context, tenderID string) (pgx.Tx, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('tender_bsm:' || $1::text, 0))`, tenderID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("advisory lock: %w", err)
	}
	return tx, nil
}

// tenderExists — тендер есть (иначе 404, а не пустой список).
func tenderExists(ctx context.Context, tx pgx.Tx, tenderID string) error {
	var ok bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM public.tenders WHERE id = $1::uuid)`, tenderID).Scan(&ok); err != nil {
		return fmt.Errorf("tender exists: %w", err)
	}
	if !ok {
		return ErrTenderBsmTenderNotFound
	}
	return nil
}

// List возвращает живые строки БСМ тендера. Только чтение: БСМ изначально пустая.
func (r *TenderBsmRepo) List(ctx context.Context, tenderID string) ([]TenderBsmItem, error) {
	tx, err := r.begin(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.List: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if err := tenderExists(ctx, tx, tenderID); err != nil {
		return nil, err
	}
	items, err := queryBsmItems(ctx, tx, tenderID, nil)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.List: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.List: commit: %w", err)
	}
	return items, nil
}

// Refresh пересчитывает группы расчёта ВЫБРАННОЙ затраты (детализации или всех
// детализаций категории). Новые группы вставляются, только если сумма
// (количество × цена) больше TenderBsmMinGroupSum. Существующие живые строки
// получают новые quantity/usage_count/material_type независимо от порога (имя,
// единицу и цену НЕ трогает); удалённые не трогаются и не воскрешаются. Ссылка на
// КП только дозаполняется: видимым строкам с пустой ссылкой она берётся из групп
// расчёта (правило — в plan), непустая не перезаписывается.
// Выпавшими считаются живые посеянные строки ЭТОЙ ЖЕ затраты, ключей которых нет
// среди ВСЕХ групп области (в том числе ниже порога): им обнуляется количество.
// Затрата строки здесь — ИСХОДНАЯ, из seed_key (вторая часть ключа), а не колонка
// detail_cost_category_id: пользователь мог перенести посеянную строку в другую.
// Строки других затрат и ранее посеянные вспомогательные в счётчики не входят.
// Новые группы дополнительно проходят plan: дубли (то же наименование и цена, что
// у живой строки тендера или другой новой группы) не вставляются.
func (r *TenderBsmRepo) Refresh(ctx context.Context, tenderID string, scope TenderBsmRefreshScope, build TenderBsmSeedBuilder, plan TenderBsmRefreshPlanner) (*TenderBsmRefreshResult, error) {
	tx, err := r.begin(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	groups, err := loadBsmGroups(ctx, tx, tenderID, scope, build)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: %w", err)
	}
	existingKeys, err := loadBsmSeedKeys(ctx, tx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: %w", err)
	}
	visible, err := loadBsmVisibleRows(ctx, tx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: %w", err)
	}
	selected, duplicates, fills := plan(groups, existingKeys, visible)
	res := &TenderBsmRefreshResult{Duplicates: duplicates}
	flags, err := upsertBsmGroups(ctx, tx, tenderID, selected)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: upsert: %w", err)
	}
	for _, inserted := range flags {
		if inserted {
			res.Added++
		} else {
			res.Updated++
		}
	}
	if res.LinksFilled, err = fillBsmLinks(ctx, tx, tenderID, fills); err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: links: %w", err)
	}

	// Ключи — ВСЕХ групп области (до порога и дедупликации). Пустой срез не должен превращаться в
	// NULL: NOT (x = ANY(NULL)) — NULL, и «выпавшей» не стала бы ни одна строка.
	keys := make([]string, 0, len(groups))
	for _, g := range groups {
		keys = append(keys, g.SeedKey)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE public.tender_bsm_items
		   SET quantity = 0, usage_count = 0, updated_at = now()
		 WHERE tender_id = $1::uuid
		   AND seed_key IS NOT NULL
		   AND deleted_at IS NULL
		   AND material_type IS DISTINCT FROM 'вспомогат.'
		   AND NOT (seed_key = ANY(COALESCE($2::text[], '{}'::text[])))
		   AND (quantity IS DISTINCT FROM 0 OR usage_count <> 0)
		   AND (($3::uuid IS NOT NULL AND split_part(seed_key, '|', 2) = $3::uuid::text)
		     OR ($3::uuid IS NULL AND split_part(seed_key, '|', 2) IN
		           (SELECT id::text FROM public.detail_cost_categories WHERE cost_category_id = $4::uuid)))`,
		tenderID, keys, scope.DetailCostCategoryID, scope.CostCategoryID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: obsolete: %w", err)
	}
	res.Obsolete = int(tag.RowsAffected())

	res.Items, err = queryBsmItems(ctx, tx, tenderID, nil)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Refresh: commit: %w", err)
	}
	return res, nil
}

// Import сопоставляет строки файла с видимыми строками БСМ (план строит plan),
// обновляет совпавшие и добавляет новые ручные строки — в одной транзакции под
// advisory-локом тендера. SQL пакетный (unnest), не по строке.
func (r *TenderBsmRepo) Import(ctx context.Context, tenderID string, costID *string, rows []TenderBsmImportRow, plan TenderBsmImportPlanner) (*TenderBsmImportResult, error) {
	tx, err := r.begin(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Import: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if err := tenderExists(ctx, tx, tenderID); err != nil {
		return nil, err
	}
	existing, err := loadBsmVisibleRows(ctx, tx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Import: %w", err)
	}
	p := plan(existing, rows)

	if len(p.Updates) > 0 {
		ids := make([]string, len(p.Updates))
		prices := make([]*string, len(p.Updates))
		units := make([]*string, len(p.Updates))
		links := make([]*string, len(p.Updates))
		costs := make([]*string, len(p.Updates))
		for i, u := range p.Updates {
			ids[i], units[i], links[i], costs[i] = u.ID, u.UnitCode, u.QuoteLink, u.DetailCostCategoryID
			if u.PricePerUnit != nil {
				s := formatBsmNumber(*u.PricePerUnit)
				prices[i] = &s
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.tender_bsm_items i
			   SET price_per_unit = COALESCE(t.price::numeric, i.price_per_unit),
			       unit_code = COALESCE(t.unit, i.unit_code),
			       quote_link = COALESCE(t.link, i.quote_link),
			       detail_cost_category_id = COALESCE(t.cost::uuid, i.detail_cost_category_id),
			       updated_at = now()
			  FROM unnest($2::uuid[], $3::text[], $4::text[], $5::text[], $6::text[]) AS t(id, price, unit, link, cost)
			 WHERE i.id = t.id AND i.tender_id = $1::uuid AND i.deleted_at IS NULL`,
			tenderID, ids, prices, units, links, costs); err != nil {
			return nil, bsmImportWriteError("update", err)
		}
	}

	if len(p.Inserts) > 0 {
		names := make([]string, len(p.Inserts))
		units := make([]string, len(p.Inserts))
		prices := make([]string, len(p.Inserts))
		links := make([]*string, len(p.Inserts))
		costs := make([]*string, len(p.Inserts))
		for i, in := range p.Inserts {
			names[i], units[i], prices[i], links[i] = in.Name, in.UnitCode, formatBsmNumber(in.PricePerUnit), in.QuoteLink
			costs[i] = costID // общая затрата — только для строк без своей
			if len(in.CostIDs) > 0 {
				costs[i] = &p.Inserts[i].CostIDs[0]
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.tender_bsm_items
			  (tender_id, seed_key, detail_cost_category_id, name, unit_code, price_per_unit, quote_link, quantity, usage_count)
			SELECT $1::uuid, NULL, t.cost::uuid, t.name, t.unit, t.price::numeric, t.link, NULL, 0
			  FROM unnest($2::text[], $3::text[], $4::text[], $5::text[], $6::text[]) AS t(cost, name, unit, price, link)`,
			tenderID, costs, names, units, prices, links); err != nil {
			return nil, bsmImportWriteError("insert", err)
		}
	}

	res := &TenderBsmImportResult{
		Added: p.Added, Updated: p.Updated, Unchanged: p.Unchanged, Skipped: p.Skipped, Duplicates: p.Duplicates,
	}
	if res.Items, err = queryBsmItems(ctx, tx, tenderID, nil); err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Import: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Import: commit: %w", err)
	}
	return res, nil
}

// bsmImportWriteError различает нарушения FK при записи импорта.
func bsmImportWriteError(op string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		switch pgErr.ConstraintName {
		case bsmFKCost:
			return ErrTenderBsmCostNotFound
		case bsmFKTender:
			return ErrTenderBsmTenderNotFound
		}
	}
	return fmt.Errorf("tenderBsmRepo.Import: %s: %w", op, err)
}

// fillBsmLinks ставит ссылки на КП строкам, у которых ссылка всё ещё пуста;
// возвращает число заполненных.
func fillBsmLinks(ctx context.Context, tx pgx.Tx, tenderID string, fills []TenderBsmLinkFill) (int, error) {
	if len(fills) == 0 {
		return 0, nil
	}
	ids := make([]string, len(fills))
	links := make([]string, len(fills))
	for i, f := range fills {
		ids[i], links[i] = f.ID, f.QuoteLink
	}
	tag, err := tx.Exec(ctx, `
		UPDATE public.tender_bsm_items i
		   SET quote_link = t.link, updated_at = now()
		  FROM unnest($2::uuid[], $3::text[]) AS t(id, link)
		 WHERE i.id = t.id AND i.tender_id = $1::uuid AND i.deleted_at IS NULL
		   AND btrim(COALESCE(i.quote_link, ''), E' \t\r\n') = ''`,
		tenderID, ids, links)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// loadBsmVisibleRows — живые невспомогательные строки тендера для сопоставления
// импорта и дозаполнения ссылок.
func loadBsmVisibleRows(ctx context.Context, tx pgx.Tx, tenderID string) ([]TenderBsmVisibleRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, name, unit_code, price_per_unit::float8, quote_link,
		       detail_cost_category_id::text, seed_key
		  FROM public.tender_bsm_items
		 WHERE tender_id = $1::uuid AND deleted_at IS NULL
		   AND material_type IS DISTINCT FROM 'вспомогат.'
		 ORDER BY id`, tenderID)
	if err != nil {
		return nil, fmt.Errorf("visible rows: %w", err)
	}
	defer rows.Close()
	var out []TenderBsmVisibleRow
	for rows.Next() {
		var v TenderBsmVisibleRow
		if err := rows.Scan(&v.ID, &v.Name, &v.UnitCode, &v.PricePerUnit, &v.QuoteLink,
			&v.DetailCostCategoryID, &v.SeedKey); err != nil {
			return nil, fmt.Errorf("scan visible row: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// loadBsmSeedKeys — seed_key всех строк тендера, живых и удалённых.
func loadBsmSeedKeys(ctx context.Context, tx pgx.Tx, tenderID string) (map[string]struct{}, error) {
	rows, err := tx.Query(ctx,
		`SELECT seed_key FROM public.tender_bsm_items WHERE tender_id = $1::uuid AND seed_key IS NOT NULL`, tenderID)
	if err != nil {
		return nil, fmt.Errorf("seed keys: %w", err)
	}
	defer rows.Close()
	out := map[string]struct{}{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("scan seed key: %w", err)
		}
		out[k] = struct{}{}
	}
	return out, rows.Err()
}

// Create добавляет ручную строку (seed_key NULL, количество NULL).
func (r *TenderBsmRepo) Create(ctx context.Context, tenderID string, in TenderBsmCreate) (*TenderBsmItem, error) {
	tx, err := r.begin(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Create: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO public.tender_bsm_items
		  (tender_id, seed_key, detail_cost_category_id, name, unit_code, price_per_unit, quote_link, quantity, usage_count)
		VALUES ($1::uuid, NULL, $2::uuid, $3, $4, $5::text::numeric, $6, NULL, 0)
		RETURNING id::text`,
		tenderID, in.DetailCostCategoryID, in.Name, in.UnitCode, formatBsmNumber(in.PricePerUnit), in.QuoteLink,
	).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			switch pgErr.ConstraintName {
			case bsmFKCost:
				return nil, ErrTenderBsmCostNotFound
			case bsmFKTender:
				return nil, ErrTenderBsmTenderNotFound
			}
		}
		return nil, fmt.Errorf("tenderBsmRepo.Create: %w", err)
	}
	return commitBsmItem(ctx, tx, tenderID, id, "tenderBsmRepo.Create")
}

// Update частично правит живую строку тендера.
func (r *TenderBsmRepo) Update(ctx context.Context, tenderID, itemID string, in TenderBsmUpdate) (*TenderBsmItem, error) {
	tx, err := r.begin(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.Update: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	args := []any{itemID, tenderID}
	sets := []string{"updated_at = now()"}
	add := func(expr string, v any) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf(expr, len(args)))
	}
	if in.Name != nil {
		add("name = $%d", *in.Name)
	}
	if in.UnitCode != nil {
		add("unit_code = $%d", *in.UnitCode)
	}
	if in.PricePerUnit != nil {
		add("price_per_unit = $%d::text::numeric", formatBsmNumber(*in.PricePerUnit))
	}
	if in.SetQuoteLink {
		add("quote_link = $%d", in.QuoteLink)
	}
	if in.SetKPFileID {
		if in.KPFileID != nil {
			// Файл должен принадлежать тендеру строки (номер без версии, как в «КП тендера»).
			var ok bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1
				                 FROM public.tender_kp_files f
				                 JOIN public.tenders t ON t.id = $2::uuid
				                WHERE f.id = $1::uuid AND btrim(f.tender_number) = btrim(t.tender_number))`,
				*in.KPFileID, tenderID).Scan(&ok); err != nil {
				return nil, fmt.Errorf("tenderBsmRepo.Update: kp file check: %w", err)
			}
			if !ok {
				return nil, ErrTenderBsmKPFileNotInTender
			}
		}
		add("kp_file_id = $%d::uuid", in.KPFileID)
	}
	if in.SetDetailCostCategoryID {
		add("detail_cost_category_id = $%d::uuid", in.DetailCostCategoryID)
	}

	var id string
	err = tx.QueryRow(ctx,
		`UPDATE public.tender_bsm_items SET `+strings.Join(sets, ", ")+`
		  WHERE id = $1::uuid AND tender_id = $2::uuid AND deleted_at IS NULL
		  RETURNING id::text`, args...).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTenderBsmItemNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			switch pgErr.ConstraintName {
			case bsmFKKPFile:
				return nil, ErrTenderBsmKPFileNotInTender // файл удалён между проверкой и записью
			case bsmFKCost:
				return nil, ErrTenderBsmCostNotFound
			}
		}
		return nil, fmt.Errorf("tenderBsmRepo.Update: %w", err)
	}
	return commitBsmItem(ctx, tx, tenderID, id, "tenderBsmRepo.Update")
}

// Delete мягко удаляет живые строки тендера; возвращает число удалённых.
func (r *TenderBsmRepo) Delete(ctx context.Context, tenderID string, ids []string) (int, error) {
	tx, err := r.begin(ctx, tenderID)
	if err != nil {
		return 0, fmt.Errorf("tenderBsmRepo.Delete: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	tag, err := tx.Exec(ctx, `
		UPDATE public.tender_bsm_items
		   SET deleted_at = now(), updated_at = now()
		 WHERE tender_id = $1::uuid AND deleted_at IS NULL AND id = ANY($2::uuid[])`, tenderID, ids)
	if err != nil {
		return 0, fmt.Errorf("tenderBsmRepo.Delete: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("tenderBsmRepo.Delete: commit: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// commitBsmItem читает строку в той же транзакции и коммитит.
func commitBsmItem(ctx context.Context, tx pgx.Tx, tenderID, itemID, op string) (*TenderBsmItem, error) {
	items, err := queryBsmItems(ctx, tx, tenderID, &itemID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	if len(items) == 0 {
		return nil, ErrTenderBsmItemNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("%s: commit: %w", op, err)
	}
	return &items[0], nil
}

// loadBsmGroups читает курсы тендера и материалы расчёта выбранной затраты и
// строит группы.
func loadBsmGroups(ctx context.Context, tx pgx.Tx, tenderID string, scope TenderBsmRefreshScope, build TenderBsmSeedBuilder) ([]TenderBsmSeedGroup, error) {
	var rates calc.CurrencyRates
	err := tx.QueryRow(ctx,
		`SELECT usd_rate::float8, eur_rate::float8, cny_rate::float8 FROM public.tenders WHERE id = $1::uuid`, tenderID,
	).Scan(&rates.USDRate, &rates.EURRate, &rates.CNYRate)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTenderBsmTenderNotFound
		}
		return nil, fmt.Errorf("tender rates: %w", err)
	}

	// ORDER BY bi.id — стабильный порядок суммирования: повторный пересчёт без
	// изменений в расчёте не должен давать «обновлённых» строк из-за шума float.
	rows, err := tx.Query(ctx, `
		SELECT bi.material_name_id::text, bi.detail_cost_category_id::text, bi.material_type::text,
		       COALESCE(NULLIF(btrim(bi.unit_code), ''), mn.unit, '') AS unit,
		       COALESCE(mn.name, '') AS name,
		       bi.quantity::float8, bi.unit_rate::float8, bi.currency_type::text, bi.delivery_price_type::text,
		       bi.delivery_amount::float8, bi.consumption_coefficient::float8,
		       (bi.parent_work_item_id IS NOT NULL) AS has_parent,
		       bi.total_amount::float8, NULLIF(btrim(bi.quote_link), '') AS quote_link
		FROM public.boq_items bi
		LEFT JOIN public.material_names mn ON mn.id = bi.material_name_id
		WHERE bi.tender_id = $1::uuid AND bi.boq_item_type IN ('мат','суб-мат','мат-комп.')
		  AND (($2::uuid IS NOT NULL AND bi.detail_cost_category_id = $2::uuid)
		    OR ($2::uuid IS NULL AND bi.detail_cost_category_id IN
		          (SELECT id FROM public.detail_cost_categories WHERE cost_category_id = $3::uuid)))
		ORDER BY bi.id`, tenderID, scope.DetailCostCategoryID, scope.CostCategoryID)
	if err != nil {
		return nil, fmt.Errorf("source materials: %w", err)
	}
	defer rows.Close()

	var src []TenderBsmSourceRow
	for rows.Next() {
		var s TenderBsmSourceRow
		if err := rows.Scan(&s.MaterialNameID, &s.DetailCostCategoryID, &s.MaterialType, &s.Unit, &s.Name,
			&s.Quantity, &s.UnitRate, &s.CurrencyType, &s.DeliveryPriceType, &s.DeliveryAmount,
			&s.ConsumptionCoefficient, &s.HasParent, &s.TotalAmount, &s.QuoteLink); err != nil {
			return nil, fmt.Errorf("scan source material: %w", err)
		}
		src = append(src, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("source materials: %w", err)
	}
	return build(src, rates), nil
}

// upsertBsmGroups вставляет НОВЫЕ группы расчёта выше порога TenderBsmMinGroupSum;
// существующие живые строки (ключ уже есть в таблице) получают новые
// quantity/usage_count/material_type независимо от порога, но только если что-то
// из них реально изменилось; удалённые не трогаются. Возвращает по элементу на
// каждую вставленную (true) или обновлённую (false) строку.
func upsertBsmGroups(ctx context.Context, tx pgx.Tx, tenderID string, groups []TenderBsmSeedGroup) ([]bool, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	keys := make([]string, len(groups))
	mnIDs := make([]*string, len(groups))
	dccIDs := make([]*string, len(groups))
	mTypes := make([]*string, len(groups))
	names := make([]string, len(groups))
	units := make([]string, len(groups))
	qtys := make([]string, len(groups))
	prices := make([]string, len(groups))
	links := make([]*string, len(groups))
	counts := make([]int32, len(groups))
	above := make([]bool, len(groups))
	for i, g := range groups {
		keys[i], mnIDs[i], dccIDs[i], mTypes[i] = g.SeedKey, g.MaterialNameID, g.DetailCostCategoryID, g.MaterialType
		names[i], units[i], links[i], counts[i] = g.Name, g.UnitCode, g.QuoteLink, int32(g.UsageCount)
		qtys[i], prices[i] = formatBsmNumber(g.Quantity), formatBsmNumber(g.PricePerUnit)
		above[i] = TenderBsmGroupAboveMinSum(g.Quantity, g.PricePerUnit)
	}

	rows, err := tx.Query(ctx, `
		INSERT INTO public.tender_bsm_items
		  (tender_id, seed_key, material_name_id, detail_cost_category_id, material_type,
		   name, unit_code, quantity, price_per_unit, quote_link, usage_count)
		SELECT $1::uuid, t.seed_key, t.mn::uuid, t.dcc::uuid, t.mt::public.material_type,
		       t.name, t.unit, t.qty::numeric, t.price::numeric, t.link, t.cnt
		  FROM unnest($2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[],
		              $8::text[], $9::text[], $10::text[], $11::int[], $12::bool[])
		       AS t(seed_key, mn, dcc, mt, name, unit, qty, price, link, cnt, above)
		 WHERE t.above OR EXISTS (SELECT 1 FROM public.tender_bsm_items e
		                           WHERE e.tender_id = $1::uuid AND e.seed_key = t.seed_key)
		ON CONFLICT (tender_id, seed_key) DO UPDATE
			SET quantity = EXCLUDED.quantity, usage_count = EXCLUDED.usage_count,
			    material_type = EXCLUDED.material_type, updated_at = now()
			WHERE public.tender_bsm_items.deleted_at IS NULL
			  AND (public.tender_bsm_items.quantity IS DISTINCT FROM EXCLUDED.quantity
			    OR public.tender_bsm_items.usage_count IS DISTINCT FROM EXCLUDED.usage_count
			    OR public.tender_bsm_items.material_type IS DISTINCT FROM EXCLUDED.material_type)
		RETURNING (xmax = 0) AS inserted`,
		tenderID, keys, mnIDs, dccIDs, mTypes, names, units, qtys, prices, links, counts, above)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bool
	for rows.Next() {
		var inserted bool
		if err := rows.Scan(&inserted); err != nil {
			return nil, err
		}
		out = append(out, inserted)
	}
	return out, rows.Err()
}

// queryBsmItems — живые строки тендера (при itemID — только эта строка) с
// полями затраты. Вспомогательные материалы (уже посеянные ранее) не отдаются;
// ручные строки (material_type NULL) видны. Порядок — как на странице: затрата,
// затем наименование.
func queryBsmItems(ctx context.Context, q bsmQuerier, tenderID string, itemID *string) ([]TenderBsmItem, error) {
	rows, err := q.Query(ctx, `
		SELECT i.id::text, i.tender_id::text, (i.seed_key IS NULL) AS is_manual,
		       i.material_name_id::text, i.detail_cost_category_id::text,
		       cc.name, dcc.name, dcc.location, dcc.order_num,
		       i.material_type::text, i.name, i.unit_code, i.quantity::float8, i.price_per_unit::float8,
		       i.quote_link, i.kp_file_id::text, kf.file_name, i.usage_count, i.created_at, i.updated_at
		  FROM public.tender_bsm_items i
		  LEFT JOIN public.tender_kp_files kf ON kf.id = i.kp_file_id
		  LEFT JOIN public.detail_cost_categories dcc ON dcc.id = i.detail_cost_category_id
		  LEFT JOIN public.cost_categories cc ON cc.id = dcc.cost_category_id
		 WHERE i.tender_id = $1::uuid AND i.deleted_at IS NULL
		   AND i.material_type IS DISTINCT FROM 'вспомогат.'
		   AND ($2::uuid IS NULL OR i.id = $2::uuid)
		 ORDER BY dcc.order_num NULLS LAST, cc.name NULLS LAST, dcc.name NULLS LAST,
		          dcc.location NULLS LAST, i.name, i.id`, tenderID, itemID)
	if err != nil {
		return nil, fmt.Errorf("query items: %w", err)
	}
	defer rows.Close()

	items := make([]TenderBsmItem, 0)
	for rows.Next() {
		var it TenderBsmItem
		if err := rows.Scan(&it.ID, &it.TenderID, &it.IsManual, &it.MaterialNameID, &it.DetailCostCategoryID,
			&it.CostCategoryName, &it.DetailCostCategoryName, &it.Location, &it.CategoryOrder,
			&it.MaterialType, &it.Name, &it.UnitCode, &it.Quantity, &it.PricePerUnit,
			&it.QuoteLink, &it.KPFileID, &it.KPFileName, &it.UsageCount, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan item: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query items: %w", err)
	}
	return items, nil
}

// formatBsmNumber — кратчайшая точная десятичная запись float64 (для ::numeric
// через text: без шума двоичного представления).
func formatBsmNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// TenderNumber возвращает номер тендера без версии (btrim) по id; ErrTenderBsmTenderNotFound — тендера нет.
func (r *TenderBsmRepo) TenderNumber(ctx context.Context, tenderID string) (string, error) {
	var num string
	err := r.pool.QueryRow(ctx,
		`SELECT btrim(tender_number) FROM public.tenders WHERE id = $1::uuid`, tenderID).Scan(&num)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrTenderBsmTenderNotFound
	}
	if err != nil {
		return "", fmt.Errorf("tenderBsmRepo.TenderNumber: %w", err)
	}
	return num, nil
}

// KPFileIDs — различные файлы КП, привязанные к не удалённым строкам БСМ тендера.
func (r *TenderBsmRepo) KPFileIDs(ctx context.Context, tenderID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT kp_file_id::text
		  FROM public.tender_bsm_items
		 WHERE tender_id = $1::uuid AND deleted_at IS NULL AND kp_file_id IS NOT NULL
		 ORDER BY 1`, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.KPFileIDs: %w", err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("tenderBsmRepo.KPFileIDs: scan: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
