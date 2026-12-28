package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Выгрузка БСМ: распознавание внешних ссылок на файлы КП, записанных в quote_link
// (docs/TENDER_KP.md, «БСМ»).

// QuoteLinksWithoutKPFile — различные quote_link не удалённых строк БСМ, не привязанных
// к файлу КП (как записаны в БД, без trim).
func (r *TenderBsmRepo) QuoteLinksWithoutKPFile(ctx context.Context, tenderID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT quote_link
		  FROM public.tender_bsm_items
		 WHERE tender_id = $1::uuid AND deleted_at IS NULL AND kp_file_id IS NULL AND quote_link IS NOT NULL
		 ORDER BY 1`, tenderID)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.QuoteLinksWithoutKPFile: %w", err)
	}
	links, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.QuoteLinksWithoutKPFile: scan: %w", err)
	}
	return links, nil
}

// KPFilesByShareHashes — файлы КП по хэшам токенов внешних ссылок в любом состоянии
// (действует, истекла, отозвана): хэш → id файла. Только файлы того же тендера (номер без версии).
func (r *TenderBsmRepo) KPFilesByShareHashes(ctx context.Context, tenderID string, hashes []string) (map[string]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT l.token_hash, f.id::text
		  FROM public.tender_kp_share_links l
		  JOIN public.tender_kp_files f ON f.id = l.file_id
		  JOIN public.tenders t ON btrim(t.tender_number) = btrim(f.tender_number)
		 WHERE t.id = $1::uuid AND l.token_hash = ANY($2::text[])`, tenderID, hashes)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmRepo.KPFilesByShareHashes: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var hash, fileID string
		if err := rows.Scan(&hash, &fileID); err != nil {
			return nil, fmt.Errorf("tenderBsmRepo.KPFilesByShareHashes: scan: %w", err)
		}
		out[hash] = fileID
	}
	return out, rows.Err()
}
