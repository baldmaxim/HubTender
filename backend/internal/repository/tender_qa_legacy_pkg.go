package repository

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Legacy-пакеты: группа «Направлено dd.mm.yyyy» листа → пакет status sent (template_version 'legacy', без файла).

type legacyPkgItem struct {
	questionID string
	versionID  string
	q          *qaxlsx.LegacyQuestion
}

// legacyPkgGroup — вопросы, которые этот прогон добавляет в пакет группы.
type legacyPkgGroup struct {
	key      string
	sheet    string
	sentDate string
	items    []legacyPkgItem
}

func (g *legacyRun) pkgGroup(sheet string, grp *qaxlsx.LegacyGroup) *legacyPkgGroup {
	key := legacyGroupKey(sheet, grp.Index)
	pg := g.groups[key]
	if pg == nil {
		pg = &legacyPkgGroup{key: key, sheet: sheet, sentDate: legacyDate(grp.SentDate)}
		g.groups[key] = pg
		g.groupOrd = append(g.groupOrd, key)
	}
	return pg
}

// packages находит или создаёт legacy-пакеты групп и добавляет в них новые вопросы.
func (g *legacyRun) packages() error {
	for _, key := range g.groupOrd {
		pg := g.groups[key]
		if len(pg.items) == 0 {
			continue
		}
		pid, created, err := g.ensurePackage(pg)
		if err != nil {
			return err
		}
		if created {
			g.res.Created.Packages++
		} else {
			g.res.Updated.Packages++
		}
		if err := g.addPackageItems(pid, pg); err != nil {
			return err
		}
		for _, it := range pg.items {
			if aid := g.answerOf[it.questionID]; aid != "" {
				if _, err := g.tx.Exec(g.ctx, `UPDATE public.tender_qa_answers SET package_id = $2::uuid WHERE id = $1::uuid`, aid, pid); err != nil {
					return fmt.Errorf("tenderQA.ApplyLegacy answer package: %w", err)
				}
			}
		}
	}
	return nil
}

// ensurePackage возвращает legacy-пакет группы; created=true, если он создан сейчас.
func (g *legacyRun) ensurePackage(pg *legacyPkgGroup) (id string, created bool, err error) {
	err = g.tx.QueryRow(g.ctx, `SELECT id::text FROM public.tender_qa_packages WHERE tender_number = $1 AND legacy_key = $2`,
		g.tn, pg.key).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("tenderQA.ApplyLegacy package lookup: %w", err)
	}
	var number int
	if err := g.tx.QueryRow(g.ctx, `SELECT COALESCE(MAX(number), 0) + 1 FROM public.tender_qa_packages WHERE tender_number = $1`,
		g.tn).Scan(&number); err != nil {
		return "", false, fmt.Errorf("tenderQA.ApplyLegacy package number: %w", err)
	}
	publicID, _, err := qaFreshIDs(g.ctx, g.tx, 0)
	if err != nil {
		return "", false, err
	}
	// Момент отправки — дата группы (полдень по Москве), иначе «сейчас»; sent_date — сама дата.
	if err := g.tx.QueryRow(g.ctx, `
		INSERT INTO public.tender_qa_packages
			(tender_number, number, public_id, status, is_legacy, legacy_key, template_version, include_notes, include_attachments,
			 formed_at, formed_by, sent_at, sent_by, sent_date)
		VALUES ($1, $2, $3, 'sent', true, $4, 'legacy', false, false,
			COALESCE((NULLIF($5, '')::date + interval '12 hours') AT TIME ZONE 'Europe/Moscow', now()), NULLIF($6, '')::uuid,
			COALESCE((NULLIF($5, '')::date + interval '12 hours') AT TIME ZONE 'Europe/Moscow', now()), NULLIF($6, '')::uuid,
			NULLIF($5, '')::date)
		RETURNING id::text`,
		g.tn, number, publicID, pg.key, pg.sentDate, g.userID).Scan(&id); err != nil {
		return "", false, fmt.Errorf("tenderQA.ApplyLegacy package insert: %w", err)
	}
	return id, true, nil
}

// addPackageItems: form_no = № из таблицы (если целый, положительный и свободный), остальным — следующий свободный.
func (g *legacyRun) addPackageItems(pid string, pg *legacyPkgGroup) error {
	rows, err := g.tx.Query(g.ctx, `SELECT form_no FROM public.tender_qa_package_items WHERE package_id = $1::uuid`, pid)
	if err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy items used: %w", err)
	}
	used := map[int]bool{}
	maxNo := 0
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return fmt.Errorf("tenderQA.ApplyLegacy items used scan: %w", err)
		}
		used[n] = true
		if n > maxNo {
			maxNo = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	formNo := make([]int, len(pg.items))
	for i, it := range pg.items { // сначала номера из таблицы
		if n, err := strconv.Atoi(strings.TrimSpace(it.q.Number)); err == nil && n > 0 && n < 1_000_000 && !used[n] {
			formNo[i] = n
			used[n] = true
			if n > maxNo {
				maxNo = n
			}
		}
	}
	for i := range pg.items { // затем следующие свободные
		if formNo[i] == 0 {
			maxNo++
			formNo[i] = maxNo
		}
	}

	_, extIDs, err := qaFreshIDs(g.ctx, g.tx, len(pg.items))
	if err != nil {
		return err
	}
	for i, it := range pg.items {
		if _, err := g.tx.Exec(g.ctx, `
			INSERT INTO public.tender_qa_package_items
				(package_id, question_id, question_version_id, form_no, external_id, text_snapshot, ref_snapshot, basis_snapshot)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''))`,
			pid, it.questionID, it.versionID, formNo[i], extIDs[i], it.q.Text, it.q.Ref, it.q.Basis); err != nil {
			return fmt.Errorf("tenderQA.ApplyLegacy package item %q: %w", it.q.Key, err)
		}
	}
	return nil
}
