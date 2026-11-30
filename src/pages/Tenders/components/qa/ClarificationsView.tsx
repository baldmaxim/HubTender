import { FC, ReactNode, useMemo, useState } from 'react';
import { Collapse, Empty, Input, Segmented, Select, Tag } from 'antd';
import { SearchOutlined } from '@ant-design/icons';
import type {
  IQaClarification,
  IQaErrorInfo,
  QaClarificationKind,
  QaExecStatus,
} from '../../../../lib/api/tenderQa.types';
import { CLARIFICATION_KIND_META, EXEC_STATUS_META } from './statusMeta';
import styles from './qa.module.css';
import pageStyles from './qaPage.module.css';

interface IClarificationsViewProps {
  items: IQaClarification[];
  loading: boolean;
  error: IQaErrorInfo | null;
  onOpen: (item: IQaClarification) => void;
  /** Выбранное уточнение (подсветка строки). */
  selectedId: string | null;
  /** Строка быстрого добавления над списком. */
  addRow?: ReactNode;
}

type KindFilter = 'all' | QaClarificationKind;

const NO_SECTION = 'Без раздела';

const mainText = (c: IQaClarification): string =>
  (c.kind === 'tz_edit' ? (c.proposed_text ?? c.original_text) : c.required_text) ?? '';

const haystack = (c: IQaClarification): string =>
  [
    `у-${c.seq}`,
    c.section,
    c.appendix,
    c.clause,
    c.original_text,
    c.proposed_text,
    c.rationale,
    c.required_text,
    c.document_ref,
    c.responsible_name,
    c.note,
  ]
    .filter(Boolean)
    .join('\n')
    .toLowerCase();

const execOptions = (Object.keys(EXEC_STATUS_META) as QaExecStatus[]).map((k) => ({
  value: k,
  label: EXEC_STATUS_META[k].label,
}));

/** Уточнения по ТЗ: группировка по разделам (Collapse), фильтры по виду и статусу выполнения. */
export const ClarificationsView: FC<IClarificationsViewProps> = ({ items, loading, error, onOpen, selectedId, addRow }) => {
  const [kind, setKind] = useState<KindFilter>('all');
  const [exec, setExec] = useState<QaExecStatus | null>(null);
  const [query, setQuery] = useState('');
  const [closedKeys, setClosedKeys] = useState<string[]>([]);

  const groups = useMemo(() => {
    const needle = query.trim().toLowerCase();
    const map = new Map<string, IQaClarification[]>();
    items
      .filter((c) => (kind === 'all' || c.kind === kind) && (exec === null || c.exec_status === exec))
      .filter((c) => !needle || haystack(c).includes(needle))
      .forEach((c) => {
        const key = c.section.trim() || NO_SECTION;
        map.set(key, [...(map.get(key) ?? []), c]);
      });
    return Array.from(map.entries()).sort((a, b) => a[0].localeCompare(b[0], 'ru'));
  }, [items, kind, exec, query]);

  const allKeys = groups.map(([key]) => key);

  return (
    <div className={styles.view}>
      <div className={styles.filters}>
        <Input
          className={styles.filterSearch}
          prefix={<SearchOutlined aria-hidden />}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          allowClear
          placeholder="Поиск по уточнениям"
          aria-label="Поиск по уточнениям"
        />
        <Segmented<KindFilter>
          value={kind}
          onChange={setKind}
          options={[
            { value: 'all', label: 'Все' },
            { value: 'tz_edit', label: CLARIFICATION_KIND_META.tz_edit.label },
            { value: 'calc_check', label: CLARIFICATION_KIND_META.calc_check.label },
          ]}
        />
        <Select
          className={styles.filterSelect}
          value={exec}
          options={execOptions}
          onChange={(v) => setExec(v ?? null)}
          allowClear
          placeholder="Статус выполнения"
        />
      </div>
      {addRow}
      {error ? <div className={styles.errorText}>Не удалось загрузить уточнения: {error.message}</div> : null}
      {groups.length === 0 ? (
        <Empty description={loading ? 'Загрузка…' : 'Уточнений нет'} />
      ) : (
        <Collapse
          activeKey={allKeys.filter((k) => !closedKeys.includes(k))}
          onChange={(keys) => {
            const open = Array.isArray(keys) ? keys : [keys];
            setClosedKeys(allKeys.filter((k) => !open.includes(k)));
          }}
          items={groups.map(([section, rows]) => ({
            key: section,
            label: (
              <span>
                {section} <span className={styles.muted}>({rows.length})</span>
              </span>
            ),
            children: (
              <ul className={styles.plainList}>
                {rows
                  .slice()
                  .sort((a, b) => a.seq - b.seq)
                  .map((c) => {
                    const kindMeta = CLARIFICATION_KIND_META[c.kind];
                    const execMeta = EXEC_STATUS_META[c.exec_status];
                    const ref = [c.appendix, c.clause].filter(Boolean).join(', ');
                    return (
                      <li key={c.id}>
                        <button
                          type="button"
                          className={`${styles.clarRow} ${c.id === selectedId ? pageStyles.clarSelected : ''}`}
                          onClick={() => onOpen(c)}
                        >
                          <span className={styles.cardHead}>
                            <strong>У-{c.seq}</strong>
                            <Tag color={kindMeta.color}>{kindMeta.label}</Tag>
                            <Tag color={execMeta.color}>{execMeta.label}</Tag>
                            {c.links.length ? (
                              <span className={styles.muted}>
                                Вопросы: {c.links.map((l) => `В-${l.question_seq}`).join(', ')}
                              </span>
                            ) : null}
                          </span>
                          {ref ? <span className={styles.muted}>{ref}</span> : null}
                          <span className={styles.fullText}>{mainText(c) || '—'}</span>
                          {c.responsible_name ? (
                            <span className={styles.muted}>Ответственный: {c.responsible_name}</span>
                          ) : null}
                        </button>
                      </li>
                    );
                  })}
              </ul>
            ),
          }))}
        />
      )}
    </div>
  );
};
