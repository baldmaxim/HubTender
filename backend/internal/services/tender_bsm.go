package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/su10/hubtender/backend/internal/calc"
	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/tenderkp"
)

// БСМ (базовая стоимость материалов) по тендеру: строки добавляются из материалов
// расчёта выбранной затраты («Обновить из расчёта», порог по сумме), импортом из
// Excel и вручную; правки пользователя.

const (
	tenderBsmNameMaxRunes  = 1000
	tenderBsmUnitMaxRunes  = 50
	tenderBsmLinkMaxRunes  = 2000
	tenderBsmPriceMax      = 1e12
	tenderBsmMaxDeleteIDs  = 2000
	tenderBsmEmptyName     = "(без наименования)"
	tenderBsmMaterialMain  = "основн."
	tenderBsmMaterialAux   = "вспомогат."
	tenderBsmQuantityScale = 1e6 // шум float при суммировании срезается до 6 знаков
)

var tenderBsmUUIDRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// TenderBsmValidationError — ошибка проверки пользовательских данных (HTTP 400).
type TenderBsmValidationError struct {
	Message string
}

func (e *TenderBsmValidationError) Error() string { return e.Message }

func bsmInvalid(format string, args ...any) error {
	return &TenderBsmValidationError{Message: fmt.Sprintf(format, args...)}
}

// IsTenderBsmUUID — каноничная запись UUID (8-4-4-4-12).
func IsTenderBsmUUID(s string) bool { return tenderBsmUUIDRe.MatchString(s) }

// ─── Посев ────────────────────────────────────────────────────────────────

type bsmGroupAcc struct {
	group   repository.TenderBsmSeedGroup
	hasMain bool
	links   map[string]int
}

// BuildTenderBsmSeed группирует материалы расчёта в строки БСМ.
//
// Цена за единицу = unit_rate × курс + доставка за ед. (тем же calc, что считает
// итоги расчёта). Нет курса валюты — посев не падает: цена = total_amount /
// эффективное количество (или 0). Группа: материал + затрата + единица + цена в
// копейках; количество группы — сумма эффективных количеств (с коэффициентом
// расхода, как в calc.CalculateBoqItemTotalAmount). Результат отсортирован по
// seed_key. Порядок суммирования — порядок входа (репозиторий отдаёт ORDER BY id).
//
// Вспомогательные материалы (material_type = 'вспомогат.') в БСМ не попадают:
// такие строки источника пропускаются, группа считается только по основным (и по
// строкам без типа). Группа из одних вспомогательных строк не создаётся.
func BuildTenderBsmSeed(rows []repository.TenderBsmSourceRow, rates calc.CurrencyRates) []repository.TenderBsmSeedGroup {
	accs := make(map[string]*bsmGroupAcc)

	for _, row := range rows {
		if row.MaterialType != nil && *row.MaterialType == tenderBsmMaterialAux {
			continue
		}
		coef := 1.0
		if !row.HasParent && row.ConsumptionCoefficient != nil && *row.ConsumptionCoefficient != 0 {
			coef = *row.ConsumptionCoefficient
		}
		qty := 0.0
		if row.Quantity != nil {
			qty = *row.Quantity
		}
		effQty := qty * coef

		price := bsmUnitPrice(row, effQty, rates)
		cents := int64(math.Round(price * 100))
		price = float64(cents) / 100

		key := fmt.Sprintf("%s|%s|%s|%d", derefStr(row.MaterialNameID), derefStr(row.DetailCostCategoryID), row.Unit, cents)
		acc, ok := accs[key]
		if !ok {
			name := strings.TrimSpace(row.Name)
			if name == "" {
				name = tenderBsmEmptyName
			}
			acc = &bsmGroupAcc{
				group: repository.TenderBsmSeedGroup{
					SeedKey:              key,
					MaterialNameID:       row.MaterialNameID,
					DetailCostCategoryID: row.DetailCostCategoryID,
					Name:                 name,
					UnitCode:             row.Unit,
					PricePerUnit:         price,
				},
				links: map[string]int{},
			}
			accs[key] = acc
		}
		acc.group.Quantity += effQty
		acc.group.UsageCount++
		if row.MaterialType != nil && *row.MaterialType == tenderBsmMaterialMain {
			acc.hasMain = true
		}
		if row.QuoteLink != nil && *row.QuoteLink != "" {
			acc.links[*row.QuoteLink]++
		}
	}

	out := make([]repository.TenderBsmSeedGroup, 0, len(accs))
	for _, acc := range accs {
		g := acc.group
		g.Quantity = math.Round(g.Quantity*tenderBsmQuantityScale) / tenderBsmQuantityScale
		if acc.hasMain {
			t := tenderBsmMaterialMain
			g.MaterialType = &t
		}
		g.QuoteLink = bsmModeLink(acc.links)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SeedKey < out[j].SeedKey })
	return out
}

// bsmUnitPrice — цена за единицу в рублях до округления.
func bsmUnitPrice(row repository.TenderBsmSourceRow, effQty float64, rates calc.CurrencyRates) float64 {
	in := calc.BoqItemAmountInput{
		BoqItemType:    calc.BoqMat,
		UnitRate:       row.UnitRate,
		DeliveryAmount: row.DeliveryAmount,
	}
	if row.CurrencyType != nil {
		in.CurrencyType = *row.CurrencyType
	}
	if row.DeliveryPriceType != nil {
		in.DeliveryPriceType = *row.DeliveryPriceType
	}

	rate, err := calc.GetCurrencyRateFromTender(in.CurrencyType, rates)
	if err == nil {
		var delivery float64
		delivery, err = calc.CalculateDeliveryUnitCost(in, rates)
		if err == nil {
			unitRate := 0.0
			if row.UnitRate != nil {
				unitRate = *row.UnitRate
			}
			return unitRate*rate + delivery
		}
	}
	var fx *calc.MissingFXRateError
	if errors.As(err, &fx) && effQty > 0 && row.TotalAmount != nil {
		return *row.TotalAmount / effQty
	}
	return 0
}

// bsmModeLink — самая частая ссылка; при равенстве — лексикографически меньшая.
func bsmModeLink(links map[string]int) *string {
	best, bestN := "", 0
	for l, n := range links {
		if n > bestN || (n == bestN && l < best) {
			best, bestN = l, n
		}
	}
	if bestN == 0 {
		return nil
	}
	return &best
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ─── Проверка пользовательских данных ────────────────────────────────────

// ValidateTenderBsmName — наименование: trim, непусто, ≤1000 символов.
func ValidateTenderBsmName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", bsmInvalid("Наименование не может быть пустым")
	}
	if utf8.RuneCountInString(s) > tenderBsmNameMaxRunes {
		return "", bsmInvalid("Наименование длиннее %d символов", tenderBsmNameMaxRunes)
	}
	return s, nil
}

// ValidateTenderBsmUnit — единица: trim, непусто, ≤50 символов.
func ValidateTenderBsmUnit(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", bsmInvalid("Единица измерения не может быть пустой")
	}
	if utf8.RuneCountInString(s) > tenderBsmUnitMaxRunes {
		return "", bsmInvalid("Единица измерения длиннее %d символов", tenderBsmUnitMaxRunes)
	}
	return s, nil
}

// ValidateTenderBsmPrice — цена: конечная, 0…1e12, округляется до копеек.
func ValidateTenderBsmPrice(v float64) (float64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, bsmInvalid("Цена должна быть числом")
	}
	if v < 0 {
		return 0, bsmInvalid("Цена не может быть отрицательной")
	}
	if v > tenderBsmPriceMax {
		return 0, bsmInvalid("Цена слишком велика")
	}
	return math.Round(v*100) / 100, nil
}

// NormalizeTenderBsmQuoteLink — ссылка: trim, ≤2000 символов, пустая → nil.
func NormalizeTenderBsmQuoteLink(s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > tenderBsmLinkMaxRunes {
		return nil, bsmInvalid("Ссылка длиннее %d символов", tenderBsmLinkMaxRunes)
	}
	return &s, nil
}

// NormalizeTenderBsmCostID — id затраты: пустой → nil, иначе валидный UUID.
func NormalizeTenderBsmCostID(s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !IsTenderBsmUUID(s) {
		return nil, bsmInvalid("Некорректный идентификатор затраты")
	}
	return &s, nil
}

// ValidateTenderBsmIDs — 1…2000 валидных UUID строк.
func ValidateTenderBsmIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, bsmInvalid("Не выбрано ни одной строки")
	}
	if len(ids) > tenderBsmMaxDeleteIDs {
		return nil, bsmInvalid("Слишком много строк за раз (максимум %d)", tenderBsmMaxDeleteIDs)
	}
	for _, id := range ids {
		if !IsTenderBsmUUID(id) {
			return nil, bsmInvalid("Некорректный идентификатор строки")
		}
	}
	return ids, nil
}

// TenderBsmCreateInput — тело POST …/bsm/items.
type TenderBsmCreateInput struct {
	Name                 string  `json:"name"`
	UnitCode             string  `json:"unit_code"`
	PricePerUnit         float64 `json:"price_per_unit"`
	QuoteLink            string  `json:"quote_link"`
	DetailCostCategoryID string  `json:"detail_cost_category_id"`
}

// TenderBsmOptUUID — необязательное поле JSON, различающее «поля нет» (Set=false),
// null (Set=true, Value=nil — очистить) и строку (Set=true, Value — UUID).
type TenderBsmOptUUID struct {
	Set   bool
	Value *string
}

// UnmarshalJSON принимает null или строку; иной тип — ошибка разбора (400).
func (o *TenderBsmOptUUID) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// TenderBsmUpdateInput — тело PATCH …/bsm/items/{itemId}; nil — поле не передано.
// KPFileID: нет поля — не трогать, null — снять привязку, UUID — привязать файл КП.
// DetailCostCategoryID: нет поля — не трогать, null или пустая строка — снять затрату,
// UUID — установить.
type TenderBsmUpdateInput struct {
	Name         *string          `json:"name"`
	UnitCode     *string          `json:"unit_code"`
	PricePerUnit *float64         `json:"price_per_unit"`
	QuoteLink    *string          `json:"quote_link"`
	KPFileID     TenderBsmOptUUID `json:"kp_file_id"`

	DetailCostCategoryID TenderBsmOptUUID `json:"detail_cost_category_id"`
}

// ValidateTenderBsmCreate проверяет и нормализует ручную строку.
func ValidateTenderBsmCreate(in TenderBsmCreateInput) (repository.TenderBsmCreate, error) {
	var out repository.TenderBsmCreate
	var err error
	if out.Name, err = ValidateTenderBsmName(in.Name); err != nil {
		return out, err
	}
	if out.UnitCode, err = ValidateTenderBsmUnit(in.UnitCode); err != nil {
		return out, err
	}
	if out.PricePerUnit, err = ValidateTenderBsmPrice(in.PricePerUnit); err != nil {
		return out, err
	}
	if out.QuoteLink, err = NormalizeTenderBsmQuoteLink(in.QuoteLink); err != nil {
		return out, err
	}
	if out.DetailCostCategoryID, err = NormalizeTenderBsmCostID(in.DetailCostCategoryID); err != nil {
		return out, err
	}
	return out, nil
}

// ValidateTenderBsmUpdate проверяет частичную правку: хотя бы одно поле.
func ValidateTenderBsmUpdate(in TenderBsmUpdateInput) (repository.TenderBsmUpdate, error) {
	var out repository.TenderBsmUpdate
	if in.Name == nil && in.UnitCode == nil && in.PricePerUnit == nil && in.QuoteLink == nil && !in.KPFileID.Set &&
		!in.DetailCostCategoryID.Set {
		return out, bsmInvalid("Не передано ни одного поля для изменения")
	}
	if in.Name != nil {
		v, err := ValidateTenderBsmName(*in.Name)
		if err != nil {
			return out, err
		}
		out.Name = &v
	}
	if in.UnitCode != nil {
		v, err := ValidateTenderBsmUnit(*in.UnitCode)
		if err != nil {
			return out, err
		}
		out.UnitCode = &v
	}
	if in.PricePerUnit != nil {
		v, err := ValidateTenderBsmPrice(*in.PricePerUnit)
		if err != nil {
			return out, err
		}
		out.PricePerUnit = &v
	}
	if in.QuoteLink != nil {
		v, err := NormalizeTenderBsmQuoteLink(*in.QuoteLink)
		if err != nil {
			return out, err
		}
		out.SetQuoteLink, out.QuoteLink = true, v
	}
	if in.KPFileID.Set {
		out.SetKPFileID = true
		if in.KPFileID.Value != nil {
			id := strings.TrimSpace(*in.KPFileID.Value)
			if !IsTenderBsmUUID(id) {
				return out, bsmInvalid("Некорректный идентификатор файла КП")
			}
			out.KPFileID = &id
		}
	}
	if in.DetailCostCategoryID.Set {
		out.SetDetailCostCategoryID = true
		if in.DetailCostCategoryID.Value != nil {
			v, err := NormalizeTenderBsmCostID(*in.DetailCostCategoryID.Value)
			if err != nil {
				return out, err
			}
			out.DetailCostCategoryID = v
		}
	}
	return out, nil
}

// ─── Сервис ───────────────────────────────────────────────────────────────

// TenderBsmService — БСМ по тендеру.
type TenderBsmService struct {
	repo *repository.TenderBsmRepo
	kp   *TenderKPService // внешние ссылки на файлы КП; nil — kp-links недоступны
}

// NewTenderBsmService creates a TenderBsmService.
func NewTenderBsmService(repo *repository.TenderBsmRepo) *TenderBsmService {
	return &TenderBsmService{repo: repo}
}

// WithKP подключает сервис «КП тендера» (доступ к КП и внешние ссылки для kp-links).
func (s *TenderBsmService) WithKP(kp *TenderKPService) *TenderBsmService {
	s.kp = kp
	return s
}

// List возвращает строки БСМ (только чтение; БСМ изначально пустая).
func (s *TenderBsmService) List(ctx context.Context, tenderID string) ([]repository.TenderBsmItem, error) {
	items, err := s.repo.List(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.List: %w", err)
	}
	return items, nil
}

// TenderBsmRefreshInput — тело POST …/bsm/refresh.
type TenderBsmRefreshInput struct {
	CostCategoryID       string `json:"cost_category_id"`
	DetailCostCategoryID string `json:"detail_cost_category_id"`
}

// ValidateTenderBsmRefreshScope проверяет область обновления: нужен хотя бы один
// id (оба проверяются как UUID); если переданы оба — главнее детализация.
func ValidateTenderBsmRefreshScope(in TenderBsmRefreshInput) (repository.TenderBsmRefreshScope, error) {
	var out repository.TenderBsmRefreshScope
	cat, err := NormalizeTenderBsmCostID(in.CostCategoryID)
	if err != nil {
		return out, err
	}
	det, err := NormalizeTenderBsmCostID(in.DetailCostCategoryID)
	if err != nil {
		return out, err
	}
	switch {
	case det != nil:
		out.DetailCostCategoryID = det
	case cat != nil:
		out.CostCategoryID = cat
	default:
		return out, bsmInvalid("Выберите затрату: категорию или детализацию")
	}
	return out, nil
}

// Refresh добавляет новые группы расчёта выбранной затраты (дороже порога, без
// дублей по наименованию и цене) и освежает количество существующих; правки не трогает.
func (s *TenderBsmService) Refresh(ctx context.Context, tenderID string, in TenderBsmRefreshInput) (*repository.TenderBsmRefreshResult, error) {
	scope, err := ValidateTenderBsmRefreshScope(in)
	if err != nil {
		return nil, err
	}
	res, err := s.repo.Refresh(ctx, tenderID, scope, BuildTenderBsmSeed, PlanTenderBsmRefreshGroups)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.Refresh: %w", err)
	}
	return res, nil
}

// Create добавляет ручную строку.
func (s *TenderBsmService) Create(ctx context.Context, tenderID string, in TenderBsmCreateInput) (*repository.TenderBsmItem, error) {
	v, err := ValidateTenderBsmCreate(in)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.Create(ctx, tenderID, v)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.Create: %w", err)
	}
	return item, nil
}

// Update частично правит строку.
func (s *TenderBsmService) Update(ctx context.Context, tenderID, itemID string, in TenderBsmUpdateInput) (*repository.TenderBsmItem, error) {
	v, err := ValidateTenderBsmUpdate(in)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.Update(ctx, tenderID, itemID, v)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.Update: %w", err)
	}
	return item, nil
}

// Delete мягко удаляет строки; возвращает число удалённых.
func (s *TenderBsmService) Delete(ctx context.Context, tenderID string, ids []string) (int, error) {
	ids, err := ValidateTenderBsmIDs(ids)
	if err != nil {
		return 0, err
	}
	n, err := s.repo.Delete(ctx, tenderID, ids)
	if err != nil {
		return 0, fmt.Errorf("tenderBsmService.Delete: %w", err)
	}
	return n, nil
}

// TenderBsmKPLinkTTLDays — срок внешней ссылки на файл КП при выгрузке БСМ (3 месяца).
const TenderBsmKPLinkTTLDays = 90

// TenderBsmKPLink — новая внешняя ссылка на файл КП, нужный строкам БСМ.
type TenderBsmKPLink struct {
	KPFileID  string     `json:"kp_file_id"`
	URL       string     `json:"url"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// TenderBsmKPQuoteLink — quote_link строки (после trim), распознанный как внешняя ссылка на файл КП.
type TenderBsmKPQuoteLink struct {
	QuoteLink string `json:"quote_link"`
	KPFileID  string `json:"kp_file_id"`
}

// TenderBsmKPLinks — ответ POST …/bsm/kp-links.
type TenderBsmKPLinks struct {
	Links      []TenderBsmKPLink      `json:"links"`
	QuoteLinks []TenderBsmKPQuoteLink `json:"quote_links"`
}

// KPLinks создаёт по одной новой 90-дневной внешней ссылке на каждый различный файл КП: привязанный
// к не удалённым строкам БСМ тендера либо указанный внешней ссылкой в quote_link строки без привязки
// (иначе постоянная ссылка ушла бы Заказчику). Нужен доступ к КП тендера (иначе 403).
// Ссылки создаются по одной; первая ошибка прерывает вызов (уже созданные ссылки остаются,
// токен по ним не выдан и они истекут сами). Файл, удалённый между чтением и созданием, пропускается.
func (s *TenderBsmService) KPLinks(ctx context.Context, p QAPrincipal, tenderID string) (*TenderBsmKPLinks, error) {
	if s.kp == nil {
		return nil, errors.New("tenderBsmService.KPLinks: KP service not configured")
	}
	num, err := s.repo.TenderNumber(ctx, tenderID)
	if err != nil {
		return nil, err
	}
	sess, err := s.kp.Open(ctx, p, num)
	if err != nil {
		return nil, err
	}
	ids, err := s.repo.KPFileIDs(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.KPLinks: %w", err)
	}
	quotes, err := s.repo.QuoteLinksWithoutKPFile(ctx, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.KPLinks: %w", err)
	}
	hashByQuote := map[string]string{}
	hashes := []string{}
	for _, raw := range quotes {
		quote := strings.TrimSpace(raw)
		if token, ok := tenderkp.ShareTokenFromLink(quote); ok {
			hashByQuote[quote] = tenderkp.HashShareToken(token)
			hashes = append(hashes, hashByQuote[quote])
		}
	}
	fileByHash, err := s.repo.KPFilesByShareHashes(ctx, tenderID, hashes)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.KPLinks: %w", err)
	}
	for _, id := range fileByHash {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := &TenderBsmKPLinks{Links: []TenderBsmKPLink{}, QuoteLinks: []TenderBsmKPQuoteLink{}}
	issued := map[string]bool{}
	for _, id := range ids {
		if issued[id] {
			continue
		}
		c, err := s.kp.CreateShareLink(ctx, sess, id, TenderBsmKPLinkTTLDays)
		if err != nil {
			var ke *KPError
			if errors.As(err, &ke) && ke.Code == KPCodeNotFound {
				continue
			}
			return nil, fmt.Errorf("tenderBsmService.KPLinks: file %s: %w", id, err)
		}
		issued[id] = true
		out.Links = append(out.Links, TenderBsmKPLink{KPFileID: id, URL: c.URL, ExpiresAt: c.ExpiresAt})
	}
	for quote, hash := range hashByQuote {
		if id := fileByHash[hash]; issued[id] {
			out.QuoteLinks = append(out.QuoteLinks, TenderBsmKPQuoteLink{QuoteLink: quote, KPFileID: id})
		}
	}
	sort.Slice(out.QuoteLinks, func(i, j int) bool { return out.QuoteLinks[i].QuoteLink < out.QuoteLinks[j].QuoteLink })
	return out, nil
}
