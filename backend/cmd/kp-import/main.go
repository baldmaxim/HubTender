// Команда kp-import переносит КП с Google Диска в «КП тендера» (docs/TENDER_KP.md).
//
//	go run ./cmd/kp-import --zip "КП Google Drive.zip"                 # dry-run (по умолчанию)
//	go run ./cmd/kp-import --zip "КП Google Drive.zip" --apply         # перенос
//	go run ./cmd/kp-import --zip "КП Google Drive.zip" --apply --only 341
//
// Вход — «Реестр КП.csv» в корне архива. Номер тендера — из колонки «тендер»;
// тендера нет в портале — его файлы пропускаются и попадают в отчёт. Повтор идемпотентен:
// существующие (номер, раздел, имя без учёта регистра) пропускаются.
//
// Окружение: DATABASE_URL; для --apply ещё S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY,
// S3_ENDPOINT, S3_REGION, S3_PATH_STYLE, S3_PREFIX. Файл .env команда не читает.
// Dry-run S3 не трогает и ничего не пишет. Секреты не печатаются.
package main

import (
	"archive/zip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/storage"
	"github.com/su10/hubtender/backend/internal/tenderkp"
)

const (
	progressEvery = 50
	putTimeout    = 15 * time.Minute
	mb            = 1 << 20
)

func main() {
	zipPath := flag.String("zip", "", "архив «КП Google Drive.zip» (обязательно)")
	apply := flag.Bool("apply", false, "выполнить перенос (без флага — dry-run)")
	only := flag.String("only", "", "только тендер с этим номером (например 341)")
	flag.Parse()
	if *zipPath == "" {
		fail("--zip обязателен")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	zr, err := zip.OpenReader(*zipPath)
	if err != nil {
		fail("архив: " + err.Error())
	}
	defer zr.Close() //nolint:errcheck
	entries := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	rows, err := readRegistry(entries)
	if err != nil {
		fail(err.Error())
	}
	items, problems := plan(rows, func(n string) bool { _, ok := entries[n]; return ok })
	if *only != "" {
		items = filterOnly(items, *only)
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fail("DATABASE_URL не задан")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fail("подключение к БД: " + err.Error())
	}
	defer pool.Close()

	var store *storage.Storage
	if *apply {
		if store, err = openStore(ctx); err != nil {
			fail(err.Error())
		}
	}
	repo := repository.NewTenderKPRepo(pool)
	repo.SetFileStore(store)
	qaRepo := repository.NewTenderQARepo(pool)

	mode := "dry-run"
	if *apply {
		mode = "apply"
	}
	fmt.Printf("режим: %s; строк в реестре: %d; к разбору: %d; отброшено при разборе: %d\n", mode, len(rows), len(items), len(problems))

	r := &runner{repo: repo, qa: qaRepo, entries: entries, apply: *apply, stats: map[string]*tenderStat{}}
	r.run(ctx, items)
	r.report(problems)
	if r.failed > 0 || len(problems) > 0 {
		os.Exit(1)
	}
}

func readRegistry(entries map[string]*zip.File) ([]regRow, error) {
	f, ok := entries[registryName]
	if !ok {
		return nil, fmt.Errorf("в архиве нет «%s» в корне", registryName)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close() //nolint:errcheck
	return parseRegistry(rc)
}

func filterOnly(items []item, number string) []item {
	out := items[:0:0]
	for _, it := range items {
		if it.Number == number {
			out = append(out, it)
		}
	}
	return out
}

func openStore(ctx context.Context) (*storage.Storage, error) {
	cfg := storage.Config{
		Endpoint: os.Getenv("S3_ENDPOINT"), Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"),
		AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY"),
		Prefix: os.Getenv("S3_PREFIX"),
	}
	cfg.PathStyle = storage.ParsePathStyle(os.Getenv("S3_PATH_STYLE"), cfg.Endpoint)
	store, err := storage.NewFromConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("S3: " + err.Error())
	}
	if !store.Enabled() {
		return nil, errors.New("S3 выключен: задайте S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY")
	}
	if err := store.Ping(ctx); err != nil {
		return nil, errors.New("S3 недоступен: " + err.Error())
	}
	fmt.Printf("S3: bucket=%s, prefix=%s\n", cfg.Bucket, store.Prefix())
	return store, nil
}

// tenderStat — счётчики по тендеру.
type tenderStat struct {
	Files, Bytes      int64
	ToImport, Present int64
	Imported, Failed  int64
	ImportedBytes     int64
	Missing           bool // тендера нет в портале
}

type runner struct {
	repo    *repository.TenderKPRepo
	qa      *repository.TenderQARepo
	entries map[string]*zip.File
	apply   bool
	stats   map[string]*tenderStat
	order   []string

	failed, done int64
	errs         []string
}

func (r *runner) stat(n string) *tenderStat {
	s, ok := r.stats[n]
	if !ok {
		s = &tenderStat{}
		r.stats[n] = s
		r.order = append(r.order, n)
	}
	return s
}

// run проходит файлы по тендерам: существование тендера, наличие файла, затем перенос.
func (r *runner) run(ctx context.Context, items []item) {
	exists := map[string]bool{}
	for _, it := range items {
		if ctx.Err() != nil {
			fmt.Fprintln(os.Stderr, "прервано")
			return
		}
		st := r.stat(it.Number)
		st.Files++
		st.Bytes += it.Row.Size
		ok, known := exists[it.Number]
		if !known {
			num, err := r.qa.ResolveTenderNumber(ctx, it.Number)
			if err != nil {
				fail("проверка тендера " + it.Number + ": " + err.Error())
			}
			ok = num != ""
			exists[it.Number] = ok
		}
		if !ok {
			st.Missing = true
			continue
		}
		present, err := r.repo.Exists(ctx, it.Number, it.Folder, it.FileName)
		if err != nil {
			r.fileFailed(st, it, err)
			continue
		}
		if present {
			st.Present++
			continue
		}
		st.ToImport++
		if !r.apply {
			continue
		}
		switch err := r.importFile(ctx, it); {
		case err == nil:
			st.Imported++
			st.ImportedBytes += it.Row.Size
		case errors.Is(err, repository.ErrKPFileExists):
			st.ToImport--
			st.Present++
		default:
			r.fileFailed(st, it, err)
		}
		r.done++
		if r.done%progressEvery == 0 {
			fmt.Printf("… обработано к переносу: %d, перенесено: %d, ошибок: %d\n", r.done, r.imported(), r.failed)
		}
	}
}

func (r *runner) imported() (n int64) {
	for _, s := range r.stats {
		n += s.Imported
	}
	return n
}

func (r *runner) fileFailed(st *tenderStat, it item, err error) {
	st.Failed++
	r.failed++
	msg := fmt.Sprintf("%s | %s | %s: %v", it.Number, it.Folder, it.FileName, err)
	r.errs = append(r.errs, msg)
	fmt.Fprintln(os.Stderr, "ОШИБКА:", msg)
}

// importFile: запись архива → временный файл (sha256 и размер сверяются с реестром ДО
// заливки) → S3 → строка. Не удалась вставка — объект удаляется.
func (r *runner) importFile(ctx context.Context, it item) error {
	zf := r.entries[it.Row.ArchivePath]
	tmp, size, sum, err := spool(zf)
	if err != nil {
		return err
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	if it.Row.SHA256 != "" && sum != it.Row.SHA256 {
		return fmt.Errorf("sha256 не совпал с реестром (архив %s…, реестр %s…)", short(sum), short(it.Row.SHA256))
	}
	if it.Row.Size >= 0 && size != it.Row.Size {
		return fmt.Errorf("размер %d не совпал с реестром %d", size, it.Row.Size)
	}
	mime := tenderkp.ResolveMime("", it.FileName)
	files := r.repo.FileStore()
	key := files.NewKey(storage.AreaKPFiles, it.Number, it.FileName)
	pctx, cancel := context.WithTimeout(ctx, putTimeout)
	defer cancel()
	if err := files.Put(pctx, key, mime, tmp, size); err != nil {
		files.DeleteQuiet(key)
		return fmt.Errorf("S3 put: %w", err)
	}
	_, err = r.repo.Create(ctx, repository.KPFileInput{
		TenderNumber: it.Number, Folder: it.Folder, FileName: it.FileName, Mime: mime, SizeBytes: size,
		SHA256: sum, StorageKey: key, Origin: "gdrive", SourcePath: it.Row.SourcePath,
		SourceModifiedAt: it.Row.Modified,
	})
	if err != nil {
		files.DeleteQuiet(key)
		return err
	}
	return nil
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func (r *runner) report(problems []problem) {
	nums := append([]string(nil), r.order...)
	sort.Slice(nums, func(i, j int) bool { return numLess(nums[i], nums[j]) })
	fmt.Printf("\n%-10s %7s %9s %11s %10s", "тендер", "файлов", "МБ", "к переносу", "уже есть")
	if r.apply {
		fmt.Printf(" %9s %7s", "перенесено", "ошибок")
	}
	fmt.Println()
	var tot tenderStat
	var missing []string
	for _, n := range nums {
		s := r.stats[n]
		if s.Missing {
			missing = append(missing, fmt.Sprintf("%s (%d файлов, %.1f МБ)", n, s.Files, float64(s.Bytes)/mb))
			continue
		}
		fmt.Printf("%-10s %7d %9.1f %11d %10d", n, s.Files, float64(s.Bytes)/mb, s.ToImport, s.Present)
		if r.apply {
			fmt.Printf(" %9d %7d", s.Imported, s.Failed)
		}
		fmt.Println()
		tot.Files += s.Files
		tot.Bytes += s.Bytes
		tot.ToImport += s.ToImport
		tot.Present += s.Present
		tot.Imported += s.Imported
		tot.ImportedBytes += s.ImportedBytes
		tot.Failed += s.Failed
	}
	if len(missing) > 0 {
		fmt.Printf("\nТендеры не найдены в портале (пропущены целиком): %s\n", strings.Join(missing, "; "))
	}
	if len(problems) > 0 {
		fmt.Printf("\nСтроки реестра, которые не удалось разобрать (%d):\n", len(problems))
		for _, p := range problems {
			fmt.Printf("  строка %d: %s\n", p.Line, p.Reason)
		}
	}
	fmt.Printf("\nИтого по найденным тендерам: файлов %d (%.1f МБ), к переносу %d, уже есть %d",
		tot.Files, float64(tot.Bytes)/mb, tot.ToImport, tot.Present)
	if r.apply {
		fmt.Printf(", перенесено %d (%.1f МБ), ошибок %d", tot.Imported, float64(tot.ImportedBytes)/mb, tot.Failed)
	} else {
		fmt.Print("\nDRY-RUN: ничего не записано; для переноса добавьте --apply")
	}
	fmt.Println()
	if len(r.errs) > 0 {
		fmt.Printf("\nОшибки по файлам (%d):\n", len(r.errs))
		for _, e := range r.errs {
			fmt.Println("  " + e)
		}
	}
}

// numLess сравнивает номера «321», «309-310» по числам.
func numLess(a, b string) bool {
	var ai, bi int
	_, _ = fmt.Sscanf(a, "%d", &ai)
	_, _ = fmt.Sscanf(b, "%d", &bi)
	if ai != bi {
		return ai < bi
	}
	return a < b
}

// spool распаковывает запись архива во временный файл, считая sha256 и размер; возвращает
// файл, спозиционированный в начало.
func spool(zf *zip.File) (*os.File, int64, string, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, 0, "", fmt.Errorf("архив: %w", err)
	}
	defer rc.Close() //nolint:errcheck
	tmp, err := os.CreateTemp("", "kp-import-*")
	if err != nil {
		return nil, 0, "", err
	}
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }
	h := newHash()
	n, err := io.Copy(io.MultiWriter(tmp, h), rc)
	if err != nil {
		cleanup()
		return nil, 0, "", fmt.Errorf("чтение из архива: %w", err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, 0, "", err
	}
	return tmp, n, hexSum(h), nil
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "kp-import:", msg)
	os.Exit(2)
}
