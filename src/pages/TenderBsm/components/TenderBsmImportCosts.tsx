import { useMemo } from 'react';
import type { FC } from 'react';
import { Alert, Select, Typography } from 'antd';
import type { ICostDetailOption } from '../hooks/useTenderBsm';
import type { IParsedBsmRow } from '../utils/parseBsmExcel';
import { BSM_SECTIONS, resolveBsmSection } from '../utils/bsmSections';
import type { BsmSectionCode } from '../utils/bsmSections';
import { getBsmCostIds, normalizeCostLabel } from '../utils/resolveBsmCost';
import type { BsmCostPicks, IBsmCostText } from '../utils/resolveBsmCost';
import styles from '../TenderBsm.module.css';

const { Text } = Typography;

const ROWS_PREVIEW = 5;

interface ITenderBsmImportCostsProps {
  rows: IParsedBsmRow[];
  hasCostColumn: boolean;
  groups: ReadonlyMap<string, IBsmCostText>;
  picks: BsmCostPicks;
  details: ICostDetailOption[];
  /** Затрата для строк без своей (выбрана в окне). */
  defaultDetailId?: string;
  onPick: (key: string, detailId: string | null) => void;
}

const problemReason = ({ match, categoryOnly }: IBsmCostText): string => {
  if (match) return 'Локация не указана, взята первая';
  return categoryOnly ? 'Указана только категория, выберите детализацию' : 'Нет в справочнике';
};

const rowNumbers = (excelRows: number[]): string =>
  excelRows.slice(0, ROWS_PREVIEW).join(', ') + (excelRows.length > ROWS_PREVIEW ? ', …' : '');

/** Разделы БСМ по строкам файла и затраты, которые нужно проверить. */
export const TenderBsmImportCosts: FC<ITenderBsmImportCostsProps> = ({
  rows,
  hasCostColumn,
  groups,
  picks,
  details,
  defaultDetailId,
  onPick,
}) => {
  const options = useMemo(() => details.map((d) => ({ value: d.value, label: d.fullLabel })), [details]);

  const sections = useMemo(() => {
    const byId = new Map(details.map((d) => [d.value, d]));
    const counts = new Map<BsmSectionCode, number>();
    let without = 0;
    rows.forEach((row) => {
      const ids = getBsmCostIds(groups.get(normalizeCostLabel(row.costText)), picks);
      const detail = byId.get(ids[0] ?? defaultDetailId ?? '');
      if (!detail) {
        without += 1;
        return;
      }
      const code = resolveBsmSection(detail.categoryName, detail.name);
      counts.set(code, (counts.get(code) ?? 0) + 1);
    });
    const list = BSM_SECTIONS.flatMap(({ code, title }) => {
      const count = counts.get(code);
      return count ? [{ title, count }] : [];
    });
    if (without > 0) list.push({ title: 'Без затраты (Прочие материалы)', count: without });
    return list;
  }, [rows, groups, picks, details, defaultDetailId]);

  const problems = [...groups.values()].filter((group) => !group.match || group.match.ambiguous);
  const unresolved = [...groups.values()].reduce(
    (sum, group) => (getBsmCostIds(group, picks).length === 0 ? sum + group.excelRows.length : sum),
    0,
  );

  return (
    <>
      {!hasCostColumn && (
        <Alert className={styles.importAlert} type="info" showIcon message="В файле нет колонки «Затрата на строительство»" />
      )}
      {sections.length > 0 && (
        <div className={styles.importInfo}>
          <Text strong>По разделам</Text>
          <ul className={styles.skipList}>
            {sections.map((section) => (
              <li key={section.title}>
                {section.title}: {section.count}
              </li>
            ))}
          </ul>
        </div>
      )}
      {problems.length > 0 && (
        <div className={styles.importInfo}>
          <Text strong>Проверьте затраты</Text>
          {problems.map((problem) => {
            const { key, text, excelRows } = problem;
            return (
              <div key={key} className={`${styles.importInfo} ${styles.fullWidth}`}>
                <Text className={styles.wrapText}>{text}</Text>
                <Text type="secondary" className={styles.wrapText}>
                  {problemReason(problem)}. Строк: {excelRows.length} (Excel:{' '}
                  {rowNumbers(excelRows)})
                </Text>
                <Select
                  className={styles.fullWidth}
                  aria-label={`Затрата для «${text}»`}
                  showSearch
                  allowClear
                  value={getBsmCostIds(groups.get(key), picks)[0]}
                  onChange={(value: string | undefined) => onPick(key, value ?? null)}
                  options={options}
                  optionFilterProp="label"
                  placeholder="Выберите затрату"
                  popupMatchSelectWidth={false}
                  virtual={false}
                  classNames={{ popup: { root: styles.filterPopup } }}
                />
              </div>
            );
          })}
        </div>
      )}
      {unresolved > 0 && (
        <Alert
          className={styles.importAlert}
          type="warning"
          showIcon
          message={`Строк, которые уйдут без своей затраты: ${unresolved}`}
        />
      )}
    </>
  );
};
