import { FC, useMemo, useState } from 'react';
import { App, AutoComplete, Button, Form, Input, Radio, Select, Space } from 'antd';
import { getQaConflict, getQaErrorInfo, uploadQaAttachment } from '../../../../lib/api/tenderQa';
import type {
  IQaQuestion,
  IQaQuestionFields,
  IQaQuestionItem,
  IQaUser,
  QaDirection,
} from '../../../../lib/api/tenderQa.types';
import { AttachmentQueue, type IQueuedFile } from './AttachmentQueue';
import { ConflictMine } from './ConflictMine';
import { useQaPositionSearch } from './hooks/useQaPositionSearch';
import { QA_CONFLICT_MESSAGE, questionLabel } from './qaFormat';
import {
  EMPTY_QUESTION_VALUES,
  EXTERNAL_FIELDS,
  VERSION_FIELDS,
  describeChanges,
  diffValues,
  filledValues,
  valuesFromQuestion,
  versionPayload,
  type IQuestionFormValues,
} from './questionFormUtils';
import { SECTION_SUGGESTIONS } from './statusMeta';
import styles from './qa.module.css';

export type QuestionFormMode = 'create' | 'edit' | 'version';

export interface IQuestionSubmit {
  fields: Partial<IQaQuestionFields>;
  submit: boolean;
  /** Только create с allowDirection. */
  direction?: QaDirection;
}

interface IQuestionFormProps {
  mode: QuestionFormMode;
  tenderNumber: string;
  /** Редактируемая запись (edit/version); для create — null. */
  base: IQaQuestion | null;
  initialValues?: Partial<IQuestionFormValues>;
  users: IQaUser[];
  questions: IQaQuestionItem[];
  /** edit: можно ли править внешние поля напрямую (иначе — только новой версией). */
  canEditExternal?: boolean;
  /** Показывать «Исходный вопрос» (для создания из уточнения — нет). */
  allowParent?: boolean;
  /** create: можно ли сразу отправить на проверку (создание из уточнения — только черновик). */
  allowSubmit?: boolean;
  /** create: показать переключатель «Наш вопрос» / «Доп. вопрос». */
  allowDirection?: boolean;
  /** Отправка на сервер; в create возвращает созданный вопрос (для загрузки вложений). */
  onSubmit: (payload: IQuestionSubmit, base: IQaQuestion | null) => Promise<IQaQuestionItem | void>;
  onDone: () => void;
  onCancel: () => void;
  /** Конфликт версий: форма уже перезаполнена из `current`, родителю — обновить карточку. */
  onConflict?: (current: IQaQuestionItem) => void;
}

export const QuestionForm: FC<IQuestionFormProps> = ({
  mode,
  tenderNumber,
  base: initialBase,
  initialValues,
  users,
  questions,
  canEditExternal = true,
  allowParent = true,
  allowSubmit = true,
  allowDirection = false,
  onSubmit,
  onDone,
  onCancel,
  onConflict,
}) => {
  const { message } = App.useApp();
  const [base, setBase] = useState<IQaQuestion | null>(initialBase);
  const [values, setValues] = useState<IQuestionFormValues>(() => ({
    ...(initialBase ? valuesFromQuestion(initialBase) : EMPTY_QUESTION_VALUES),
    ...initialValues,
  }));
  const [queue, setQueue] = useState<IQueuedFile[]>([]);
  const [saving, setSaving] = useState(false);
  const [mine, setMine] = useState<string | null>(null);
  const [direction, setDirection] = useState<QaDirection>('outgoing');
  const positions = useQaPositionSearch(tenderNumber);

  const set = <K extends keyof IQuestionFormValues>(key: K, value: IQuestionFormValues[K]) =>
    setValues((prev) => ({ ...prev, [key]: value }));

  const visible = (key: keyof IQuestionFormValues) => mode !== 'version' || VERSION_FIELDS.includes(key);
  const disabled = (key: keyof IQuestionFormValues) =>
    mode === 'edit' && !canEditExternal && EXTERNAL_FIELDS.includes(key);

  const sectionOptions = useMemo(() => {
    const seen = new Set<string>(SECTION_SUGGESTIONS);
    questions.forEach((q) => {
      const s = (q.section ?? '').trim();
      if (s) seen.add(s);
    });
    return Array.from(seen).map((value) => ({ value }));
  }, [questions]);

  const parentOptions = useMemo(
    () =>
      questions
        .filter((q) => q.id !== base?.id)
        .map((q) => ({ value: q.id, label: questionLabel(q.seq, q.text) })),
    [questions, base?.id],
  );

  const userOptions = useMemo(() => users.map((u) => ({ value: u.id, label: u.full_name })), [users]);

  const positionOptions = useMemo(() => {
    const rows = positions.options.map((p) => ({
      value: p.id,
      label: `${p.position_number} · ${p.work_name}`,
    }));
    const current = base?.client_position;
    if (current && !rows.some((r) => r.value === current.id)) {
      rows.unshift({ value: current.id, label: `${current.position_number} · ${current.work_name}` });
    }
    return rows;
  }, [positions.options, base?.client_position]);

  const showPosition = mode !== 'version' && (Boolean(base?.client_position) || positions.available === true);

  const uploadQueue = async (questionId: string) => {
    const failed: string[] = [];
    for (const item of queue) {
      try {
        await uploadQaAttachment(tenderNumber, {
          ownerType: 'question',
          ownerId: questionId,
          isExternal: item.external,
          file: item.file,
        });
      } catch {
        failed.push(item.file.name);
      }
    }
    if (failed.length) message.warning(`Не загружены файлы: ${failed.join(', ')}`);
  };

  const handleSubmit = async (submit: boolean) => {
    if (!values.text.trim()) {
      message.warning('Введите текст вопроса');
      return;
    }
    let fields: Partial<IQaQuestionFields>;
    if (mode === 'create') fields = filledValues(values);
    else if (mode === 'version') fields = versionPayload(values);
    else {
      fields = base ? diffValues(values, valuesFromQuestion(base)) : {};
      if (Object.keys(fields).length === 0) {
        message.info('Нет изменений');
        onCancel();
        return;
      }
    }
    setSaving(true);
    try {
      const result = await onSubmit(
        mode === 'create' && allowDirection ? { fields, submit, direction } : { fields, submit },
        base,
      );
      if (mode === 'create' && result && queue.length) await uploadQueue(result.id);
      onDone();
    } catch (err) {
      const current = getQaConflict<IQaQuestionItem>(err);
      if (current && base) {
        message.warning(QA_CONFLICT_MESSAGE);
        const text = describeChanges(values, valuesFromQuestion(base), users);
        setMine(text || null);
        setBase(current);
        setValues(valuesFromQuestion(current));
        onConflict?.(current);
      } else {
        message.error(getQaErrorInfo(err).message);
      }
    } finally {
      setSaving(false);
    }
  };

  const primaryLabel =
    mode === 'version'
      ? 'Отправить новую версию'
      : mode === 'edit'
        ? 'Сохранить'
        : allowSubmit
          ? 'Создать и отправить на проверку'
          : 'Создать черновик';

  return (
    <Form layout="vertical" className={styles.form}>
      {mine ? <ConflictMine text={mine} onDismiss={() => setMine(null)} /> : null}

      {mode === 'create' && allowDirection ? (
        <Form.Item label="Вид">
          <Radio.Group value={direction} onChange={(e) => setDirection(e.target.value as QaDirection)}>
            <Radio value="outgoing">Наш вопрос заказчику</Radio>
            <Radio value="incoming">Доп. вопрос (от заказчика или другого участника)</Radio>
          </Radio.Group>
        </Form.Item>
      ) : null}

      <Form.Item label="Вопрос" required>
        <Input.TextArea
          value={values.text}
          onChange={(e) => set('text', e.target.value)}
          autoSize={{ minRows: 4, maxRows: 14 }}
          maxLength={32000}
          allowClear
          disabled={disabled('text')}
          placeholder="Текст вопроса Заказчику"
        />
      </Form.Item>

      <div className={styles.formGrid}>
        {visible('section') ? (
          <Form.Item label="Раздел">
            <AutoComplete
              value={values.section}
              options={sectionOptions}
              onChange={(v) => set('section', v ?? '')}
              filterOption={(input, option) => (option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
              allowClear
              disabled={disabled('section')}
              placeholder="Общестрой, Фасад, остекление…"
            />
          </Form.Item>
        ) : null}
        {visible('doc_cipher') ? (
          <Form.Item label="Шифр">
            <Input value={values.doc_cipher} onChange={(e) => set('doc_cipher', e.target.value)} allowClear disabled={disabled('doc_cipher')} maxLength={500} />
          </Form.Item>
        ) : null}
        {visible('doc_sheet') ? (
          <Form.Item label="Лист">
            <Input value={values.doc_sheet} onChange={(e) => set('doc_sheet', e.target.value)} allowClear disabled={disabled('doc_sheet')} maxLength={500} />
          </Form.Item>
        ) : null}
        {visible('responsible_id') ? (
          <Form.Item label="Ответственный">
            <Select
              value={values.responsible_id}
              options={userOptions}
              onChange={(v) => set('responsible_id', v ?? null)}
              showSearch
              optionFilterProp="label"
              allowClear
              placeholder="Выберите сотрудника"
            />
          </Form.Item>
        ) : null}
      </div>

      {visible('basis') ? (
        <Form.Item label="Основание">
          <Input.TextArea
            value={values.basis}
            onChange={(e) => set('basis', e.target.value)}
            autoSize={{ minRows: 2, maxRows: 8 }}
            maxLength={5000}
            allowClear
            disabled={disabled('basis')}
          />
        </Form.Item>
      ) : null}

      {visible('external_note') ? (
        <Form.Item label="Пояснение для заказчика">
          <Input.TextArea
            value={values.external_note}
            onChange={(e) => set('external_note', e.target.value)}
            autoSize={{ minRows: 2, maxRows: 8 }}
            maxLength={10000}
            allowClear
            disabled={disabled('external_note')}
          />
        </Form.Item>
      ) : null}

      {visible('doc_link') ? (
        <Form.Item label="Ссылка на документ">
          <Input value={values.doc_link} onChange={(e) => set('doc_link', e.target.value)} allowClear maxLength={2000} placeholder="https://…" />
        </Form.Item>
      ) : null}

      {visible('internal_note') ? (
        <Form.Item label="Внутренняя заметка (не уходит заказчику)">
          <Input.TextArea
            value={values.internal_note}
            onChange={(e) => set('internal_note', e.target.value)}
            autoSize={{ minRows: 2, maxRows: 8 }}
            maxLength={10000}
            allowClear
          />
        </Form.Item>
      ) : null}

      {showPosition ? (
        <Form.Item label="Позиция Заказчика">
          <Select
            value={values.client_position_id}
            options={positionOptions}
            onChange={(v) => set('client_position_id', v ?? null)}
            onSearch={positions.search}
            loading={positions.loading}
            filterOption={false}
            showSearch
            allowClear
            placeholder="Номер или наименование работы"
          />
        </Form.Item>
      ) : null}

      {allowParent && visible('parent_question_id') && parentOptions.length > 0 ? (
        <Form.Item label="Исходный вопрос (это уточнение к…)">
          <Select
            value={values.parent_question_id}
            options={parentOptions}
            onChange={(v) => set('parent_question_id', v ?? null)}
            showSearch
            optionFilterProp="label"
            allowClear
            placeholder="Не выбран"
          />
        </Form.Item>
      ) : null}

      {mode === 'create' ? (
        <Form.Item label="Вложения">
          <AttachmentQueue value={queue} onChange={setQueue} external />
        </Form.Item>
      ) : null}

      <div className={styles.formFooter}>
        <Space wrap>
          <Button type="primary" loading={saving} onClick={() => void handleSubmit(mode === 'create' && allowSubmit)}>
            {primaryLabel}
          </Button>
          {mode === 'create' && allowSubmit ? (
            <Button loading={saving} onClick={() => void handleSubmit(false)}>
              Сохранить черновик
            </Button>
          ) : null}
          <Button onClick={onCancel} disabled={saving}>
            Отмена
          </Button>
        </Space>
      </div>
    </Form>
  );
};
