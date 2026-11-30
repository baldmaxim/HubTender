import { FC, KeyboardEvent, useMemo, useRef, useState } from 'react';
import { App, AutoComplete, Button, Input, Select } from 'antd';
import type { TextAreaRef } from 'antd/es/input/TextArea';
import { PlusOutlined } from '@ant-design/icons';
import { createQaQuestion, getQaErrorInfo } from '../../../../lib/api/tenderQa';
import type { IQaQuestionCreate, IQaUser, QaDirection } from '../../../../lib/api/tenderQa.types';
import { SECTION_SUGGESTIONS } from './statusMeta';
import styles from './qaPage.module.css';

interface IQuestionQuickAddProps {
  tenderNumber: string;
  users: IQaUser[];
  /** Разделы, уже встречающиеся в вопросах (подсказки). */
  sections: string[];
  onCreated: () => void;
}

const DIRECTION_OPTIONS = [
  { value: 'outgoing', label: 'Наш вопрос' },
  { value: 'incoming', label: 'Доп. вопрос' },
];

const clean = (v: string): string | undefined => {
  const s = v.trim();
  return s === '' ? undefined : s;
};

/** Строка быстрого добавления вопроса над таблицей: добавить — Enter в кнопке или Ctrl+Enter в тексте. */
export const QuestionQuickAdd: FC<IQuestionQuickAddProps> = ({ tenderNumber, users, sections, onCreated }) => {
  const { message } = App.useApp();
  const textRef = useRef<TextAreaRef>(null);
  const [direction, setDirection] = useState<QaDirection>('outgoing');
  const [section, setSection] = useState('');
  const [cipher, setCipher] = useState('');
  const [sheet, setSheet] = useState('');
  const [text, setText] = useState('');
  const [responsible, setResponsible] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const sectionOptions = useMemo(
    () => Array.from(new Set<string>([...SECTION_SUGGESTIONS, ...sections])).map((value) => ({ value })),
    [sections],
  );
  const userOptions = useMemo(() => users.map((u) => ({ value: u.id, label: u.full_name })), [users]);

  const add = async () => {
    if (!text.trim()) {
      message.warning('Введите текст вопроса');
      textRef.current?.focus();
      return;
    }
    const payload: IQaQuestionCreate = {
      text: text.trim(),
      direction,
      section: clean(section),
      doc_cipher: clean(cipher),
      doc_sheet: clean(sheet),
      responsible_id: responsible ?? undefined,
    };
    setSaving(true);
    try {
      await createQaQuestion(tenderNumber, payload);
      setSection('');
      setCipher('');
      setSheet('');
      setText('');
      setResponsible(null);
      message.success('Вопрос добавлен (черновик)');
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
    <div className={styles.quickAdd} role="group" aria-label="Добавить вопрос">
      <div className={styles.quickRow}>
        <Select
          className={styles.quickField}
          value={direction}
          options={DIRECTION_OPTIONS}
          onChange={(v) => setDirection(v)}
          aria-label="Вид вопроса"
        />
        <AutoComplete
          className={styles.quickField}
          value={section}
          options={sectionOptions}
          onChange={(v) => setSection(v ?? '')}
          filterOption={(input, option) => (option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
          allowClear
          placeholder="Раздел"
        />
        <Input
          className={styles.quickField}
          value={cipher}
          onChange={(e) => setCipher(e.target.value)}
          maxLength={500}
          allowClear
          placeholder="Шифр"
          aria-label="Шифр"
        />
        <Input
          className={styles.quickField}
          value={sheet}
          onChange={(e) => setSheet(e.target.value)}
          maxLength={500}
          allowClear
          placeholder="Лист"
          aria-label="Лист"
        />
        <Select
          className={styles.quickField}
          value={responsible}
          options={userOptions}
          onChange={(v) => setResponsible(v ?? null)}
          showSearch
          optionFilterProp="label"
          allowClear
          placeholder="Ответственный"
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
          placeholder="Текст вопроса Заказчику (Ctrl+Enter — добавить)"
          aria-label="Текст вопроса"
        />
        <Button className={styles.quickButton} type="primary" icon={<PlusOutlined />} loading={saving} onClick={() => void add()}>
          Добавить
        </Button>
      </div>
    </div>
  );
};
