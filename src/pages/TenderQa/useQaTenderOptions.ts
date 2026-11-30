import { useEffect, useMemo, useState } from 'react';
import { fetchTenders } from '../../lib/api/tenders';
import type { Tender } from '../../lib/types/types';

export interface IQaTenderOption {
  /** Номер тендера — ключ раздела «Вопросы и уточнения» (без версии расчёта). */
  number: string;
  /** Последняя версия расчёта с этим номером. */
  latest: Tender;
  qaFormLink: string | null;
  tzLink: string | null;
}

/** Тендеры для выбора: одна запись на номер (версии схлопнуты), порядок — номер по убыванию. */
export const useQaTenderOptions = (): { options: IQaTenderOption[]; loading: boolean } => {
  const [tenders, setTenders] = useState<Tender[] | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetchTenders()
      .then((list) => {
        if (!cancelled) setTenders(list);
      })
      .catch(() => {
        if (!cancelled) setTenders([]);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const options = useMemo(() => {
    const byNumber = new Map<string, Tender[]>();
    (tenders ?? []).forEach((t) => {
      if (!t.tender_number) return;
      byNumber.set(t.tender_number, [...(byNumber.get(t.tender_number) ?? []), t]);
    });
    // fetchTenders уже отсортирован: внутри номера первая запись — последняя версия.
    return Array.from(byNumber.entries()).map(([number, versions]) => ({
      number,
      latest: versions[0],
      qaFormLink: versions.find((v) => v.qa_form_link)?.qa_form_link ?? null,
      tzLink: versions.find((v) => v.tz_link)?.tz_link ?? null,
    }));
  }, [tenders]);

  return { options, loading: tenders === null };
};
