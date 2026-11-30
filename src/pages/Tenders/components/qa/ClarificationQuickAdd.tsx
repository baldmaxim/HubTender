import { FC, KeyboardEvent, useMemo, useRef, useState } from 'react';
import { App, AutoComplete, Button, Input, Select } from 'antd';
import type { TextAreaRef } from 'antd/es/input/TextArea';
import { PlusOutlined } from '@ant-design/icons';
import { createQaClarification, getQaErrorInfo } from '../../../../lib/api/tenderQa';
import type { QaClarificationKind } from '../../../../lib/api/tenderQa.types';
import { CLARIFICATION_KIND_META } from './statusMeta';
import styles from './qaPage.module.css';

interface IClarificationQuickAddProps {
  tenderNumber: string;
  sections: string[];
  onCreated: () => void;
}

const KIND_OPTIONS = (Object.keys(CLARIFICATION_KIND_META) as QaClarificationKind[]).map((k) => ({
  value: k,
  label: CLARIFICATION_KIND_META[k].label,
}));

const TEXT_PLACEHOLDER: Record<QaClarificationKind, string> = {
  tz_edit: 'Предлагаемая редакция СУ-10 (Ctrl+Enter — добавить)',
  calc_check: 'Что учесть в расчёте (Ctrl+Enter — добавить)',
};

/** Строка быстрого добавления уточнения: вид, раздел, основной текст; остальное — в карточке справа. */
export const ClarificationQuickAdd: FC<IClarificationQuickAddProps> = ({ tenderNumber, sections, onCreated }) => {
  const { message } = App.useApp();
  const textRef = useRef<TextAreaRef>(null);
  const [kind, setKind] = useState<QaClarificationKind>('tz_edit');
  const [section, setSection] = useState('');
  const [text, setText] = useState('');
  const [saving, setSaving] = useState(false);
  const sectionOptions = useMemo(() => sections.map((value) => ({ value })), [sections]);

  const add = async () => {
    if (!section.trim()) {
      message.warning('Укажите раздел');
      return;
    }
    if (!text.trim()) {
      message.warning('Введите текст уточнения');
      textRef.current?.focus();
      return;
    }
    setSaving(true);
    try {
      await createQaClarification(tenderNumber, {
        kind,
        section: section.trim(),
        ...(kind === 'tz_edit' ? { proposed_text: text.trim() } : { required_text: text.trim() }),
      });
      setSection('');
      setText('');
      message.success('Уточнение добавлено');
      onCreated();
      textRef.current?.focus();
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setSaving(false);
    }
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      if (!saving) void add();
    }
  };

  return (
    <div className={styles.quickAdd} role="group" aria-label="Добавить уточнение">
      <div className={styles.quickRow}>
        <Select
          className={styles.quickField}
          value={kind}
          options={KIND_OPTIONS}
          onChange={(v) => setKind(v)}
          aria-label="Вид уточнения"
        />
        <AutoComplete
          className={styles.quickField}
          value={section}
          options={sectionOptions}
          onChange={(v) => setSection(v ?? '')}
          filterOption={(input, option) => (option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
          allowClear
          placeholder="Раздел (обязательно)"
        />
      </div>
      <div className={styles.quickRow}>
        <Input.TextArea
          ref={textRef}
          className={styles.quickText}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={handleKeyDown}
          autoSize={{ minRows: 1, maxRows: 6 }}
          maxLength={32000}
          allowClear
          placeholder={TEXT_PLACEHOLDER[kind]}
          aria-label="Основной текст уточнения"
        />
        <Button className={styles.quickButton} type="primary" icon={<PlusOutlined />} loading={saving} onClick={() => void add()}>
          Добавить
        </Button>
      </div>
    </div>
  );
};
