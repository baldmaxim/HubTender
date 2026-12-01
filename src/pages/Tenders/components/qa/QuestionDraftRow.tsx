import { DragEvent, FC, KeyboardEvent, useMemo, useRef, useState } from 'react';
import { App, AutoComplete, Button, Input, Popconfirm, Select } from 'antd';
import type { TextAreaRef } from 'antd/es/input/TextArea';
import { DownOutlined, UpOutlined } from '@ant-design/icons';
import { createQaQuestion, getQaErrorInfo, uploadQaAttachment } from '../../../../lib/api/tenderQa';
import type { IQaQuestionCreate, IQaQuestionItem, IQaUser, QaDirection } from '../../../../lib/api/tenderQa.types';
import type { IQuestionDraft } from './hooks/useQuestionDraft';
import { AttachmentQueue } from './AttachmentQueue';
import { usePasteFiles } from './hooks/usePasteFiles';
import { appendQueued } from './qaFiles';
import { SECTION_SUGGESTIONS } from './statusMeta';
import styles from './qaQuestions.module.css';

interface IQuestionDraftRowProps {
  tenderNumber: string;
  users: IQaUser[];
  /** Разделы, уже встречающиеся в вопросах (подсказки). */
  sections: string[];
  draft: IQuestionDraft;
  /** Вопрос создан; failedFiles — сколько файлов не загрузилось (вопрос при этом сохранён). */
  onCreated: (created: IQaQuestionItem, failedFiles: number) => void;
  /** Закрыть строку добавления (Esc или «Отмена»). */
  onClose: () => void;
}

const DIRECTION_OPTIONS = [
  { value: 'outgoing', label: 'Наш вопрос' },
  { value: 'incoming', label: 'Доп. вопрос' },
];

const clean = (v: string): string | undefined => {
  const s = v.trim();
  return s === '' ? undefined : s;
};

/** Строка добавления вопроса: текст, файлы (скрепка, Ctrl+V, перетаскивание), раздел, «Ещё». Ctrl/Cmd+Enter — сохранить. */
export const QuestionDraftRow: FC<IQuestionDraftRowProps> = ({
  tenderNumber,
  users,
  sections,
  draft,
  onCreated,
  onClose,
}) => {
  const { message } = App.useApp();
  const textRef = useRef<TextAreaRef>(null);
  const rootRef = useRef<HTMLDivElement>(null);
  const [saving, setSaving] = useState(false);
  const [more, setMore] = useState(false);
  const [dragOver, setDragOver] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const { values, setValue, queue, setQueue } = draft;

  const sectionOptions = useMemo(
    () => Array.from(new Set<string>([...SECTION_SUGGESTIONS, ...sections])).map((value) => ({ value })),
    [sections],
  );
  const userOptions = useMemo(() => users.map((u) => ({ value: u.id, label: u.full_name })), [users]);

  const addFiles = (files: File[]) => setQueue(appendQueued(queue, files, true, (text) => message.error(text)));

  // Ctrl+V: файл или скриншот из буфера — в очередь, где бы в строке ни стоял фокус (и при фокусе на странице).
  usePasteFiles(rootRef, addFiles, { fallbackToBody: true });

  const save = async () => {
    const text = values.text.trim();
    if (!text) {
      message.warning('Введите текст вопроса');
      textRef.current?.focus();
      return;
    }
    const payload: IQaQuestionCreate = {
      text,
      direction: values.direction,
      section: clean(values.section),
      doc_cipher: clean(values.cipher),
      doc_sheet: clean(values.sheet),
      responsible_id: values.responsibleId ?? undefined,
    };
    setSaving(true);
    try {
      const created = await createQaQuestion(tenderNumber, payload);
      let failed = 0;
      for (const item of queue) {
        try {
          await uploadQaAttachment(tenderNumber, {
            ownerType: 'question',
            ownerId: created.id,
            isExternal: item.external,
            file: item.file,
          });
        } catch {
          failed += 1;
        }
      }
      draft.reset();
      setMore(false);
      onCreated(created, failed);
      textRef.current?.focus();
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setSaving(false);
    }
  };

  const requestClose = () => {
    if (draft.dirty) setConfirmOpen(true);
    else onClose();
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      if (!saving) void save();
    } else if (e.key === 'Escape') {
      e.stopPropagation();
      requestClose();
    }
  };

  const handleDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragOver(false);
    addFiles(Array.from(e.dataTransfer.files));
  };

  return (
    <div
      ref={rootRef}
      tabIndex={-1}
      className={`${styles.draft} ${styles.pasteScope} ${dragOver ? styles.draftDrop : ''}`}
      role="group"
      aria-label="Новый вопрос"
      onKeyDown={handleKeyDown}
      onClick={(e) => e.stopPropagation()}
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes('Files')) {
          e.preventDefault();
          setDragOver(true);
        }
      }}
      onDragLeave={() => setDragOver(false)}
      onDrop={handleDrop}
    >
      <Input.TextArea
        ref={textRef}
        value={values.text}
        onChange={(e) => setValue('text', e.target.value)}
        autoFocus
        autoSize={{ minRows: 2, maxRows: 8 }}
        maxLength={32000}
        allowClear
        placeholder="Текст вопроса (Ctrl+Enter — сохранить, Ctrl+V — вставить скриншот)"
        aria-label="Текст вопроса"
      />
      <div className={styles.draftBar}>
        <AttachmentQueue value={queue} onChange={setQueue} variant="thumbs" external disabled={saving} />
        <AutoComplete
          className={styles.draftSection}
          value={values.section}
          options={sectionOptions}
          onChange={(v) => setValue('section', v ?? '')}
          filterOption={(input, option) => (option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
          allowClear
          placeholder="Раздел"
          aria-label="Раздел"
        />
        <Button
          icon={more ? <UpOutlined /> : <DownOutlined />}
          iconPosition="end"
          aria-expanded={more}
          onClick={() => setMore((v) => !v)}
        >
          Ещё
        </Button>
        <span className={styles.spacer} />
        <Popconfirm
          title="Отменить ввод?"
          okText="Отменить"
          cancelText="Продолжить"
          open={confirmOpen}
          onConfirm={() => {
            setConfirmOpen(false);
            draft.reset();
            onClose();
          }}
          onCancel={() => setConfirmOpen(false)}
        >
          <Button disabled={saving} onClick={requestClose}>
            Отмена
          </Button>
        </Popconfirm>
        <Button type="primary" loading={saving} onClick={() => void save()}>
          Сохранить
        </Button>
      </div>
      {more ? (
        <div className={styles.draftMore}>
          <Select<QaDirection>
            value={values.direction}
            options={DIRECTION_OPTIONS}
            onChange={(v) => setValue('direction', v)}
            aria-label="Вид вопроса"
          />
          <Input
            value={values.cipher}
            onChange={(e) => setValue('cipher', e.target.value)}
            maxLength={500}
            allowClear
            placeholder="Шифр"
            aria-label="Шифр"
          />
          <Input
            value={values.sheet}
            onChange={(e) => setValue('sheet', e.target.value)}
            maxLength={500}
            allowClear
            placeholder="Лист"
            aria-label="Лист"
          />
          <Select
            value={values.responsibleId}
            options={userOptions}
            onChange={(v) => setValue('responsibleId', v ?? null)}
            showSearch
            optionFilterProp="label"
            allowClear
            placeholder="Ответственный"
            aria-label="Ответственный"
          />
        </div>
      ) : null}
    </div>
  );
};
