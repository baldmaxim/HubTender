import { FC } from 'react';
import { Collapse, Tag } from 'antd';
import type {
  IQaAuditEntry,
  IQaQuestionClarification,
  IQaQuestionPackage,
} from '../../../../lib/api/tenderQa.types';
import { formatDate, formatDateTime } from './qaFormat';
import {
  AUDIT_ACTION_LABEL,
  CLARIFICATION_KIND_META,
  EXEC_STATUS_META,
  PACKAGE_STATUS_META,
} from './statusMeta';
import styles from './qa.module.css';

/** «Пакеты»: в какие пакеты входил вопрос; в раскрытии — строки со снимками текста. */
export const QuestionPackagesBlock: FC<{ packages: IQaQuestionPackage[] }> = ({ packages }) => {
  if (packages.length === 0) return <span className={styles.muted}>Вопрос не входил в пакеты</span>;
  return (
    <Collapse
      size="small"
      items={packages.map((p) => {
        const meta = PACKAGE_STATUS_META[p.status];
        return {
          key: p.id,
          label: (
            <span>
              Пакет № {p.number} <Tag color={meta?.color}>{meta?.label ?? p.status}</Tag>
              <span className={styles.muted}>
                {p.sent_date ? `отправлен ${formatDate(p.sent_date)}` : `сформирован ${formatDate(p.formed_at)}`}
                {p.outgoing_ref ? ` · ${p.outgoing_ref}` : ''}
              </span>
            </span>
          ),
          children: (
            <ul className={styles.plainList}>
              {p.items.map((it) => (
                <li key={it.external_id}>
                  <div className={styles.muted}>
                    № {it.form_no} · версия {it.version_no} · {it.external_id}
                    {it.active ? '' : ' · не активна'}
                  </div>
                  <div className={styles.pre}>{it.text_snapshot}</div>
                </li>
              ))}
            </ul>
          ),
        };
      })}
    />
  );
};

/** «Связанные уточнения». */
export const QuestionClarificationsBlock: FC<{ items: IQaQuestionClarification[] }> = ({ items }) => {
  if (items.length === 0) return <span className={styles.muted}>Нет связанных уточнений</span>;
  return (
    <ul className={styles.plainList}>
      {items.map((c) => (
        <li key={c.id} className={styles.inlineRow}>
          <Tag color={CLARIFICATION_KIND_META[c.kind]?.color}>У-{c.seq}</Tag>
          <span>
            {c.section}
            {c.appendix ? `, ${c.appendix}` : ''}
            {c.clause ? `, ${c.clause}` : ''}
          </span>
          <Tag color={EXEC_STATUS_META[c.exec_status]?.color}>{EXEC_STATUS_META[c.exec_status]?.label}</Tag>
        </li>
      ))}
    </ul>
  );
};

const auditDetails = (details: Record<string, unknown> | null): string => {
  if (!details) return '';
  const parts: string[] = [];
  if (typeof details.reason === 'string' && details.reason) parts.push(`причина: ${details.reason}`);
  if (Array.isArray(details.fields)) parts.push(`поля: ${details.fields.join(', ')}`);
  return parts.join('; ');
};

/** «Журнал» — последние записи аудита. */
export const QuestionAuditBlock: FC<{ items: IQaAuditEntry[] }> = ({ items }) => {
  if (items.length === 0) return <span className={styles.muted}>Журнал пуст</span>;
  return (
    <Collapse
      size="small"
      items={[
        {
          key: 'audit',
          label: `Журнал изменений (${items.length})`,
          children: (
            <ul className={styles.plainList}>
              {items.map((a) => (
                <li key={a.id}>
                  <span className={styles.muted}>{formatDateTime(a.at)}</span>
                  {' · '}
                  {a.user_name ?? '—'}
                  {' · '}
                  {AUDIT_ACTION_LABEL[a.action] ?? a.action}
                  {auditDetails(a.details) ? <span className={styles.muted}> ({auditDetails(a.details)})</span> : null}
                </li>
              ))}
            </ul>
          ),
        },
      ]}
    />
  );
};
