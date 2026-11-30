import { FC, useMemo, useState } from 'react';
import { App, AutoComplete, Button, Form, Input, Popconfirm, Select, Space, Tag } from 'antd';
import { LeftOutlined } from '@ant-design/icons';
import {
  deleteQaClarification,
  getQaConflict,
  getQaErrorInfo,
  patchQaClarification,
  replaceQaClarificationLinks,
} from '../../../../lib/api/tenderQa';
import type {
  IQaClarification,
  IQaMe,
  IQaQuestionItem,
  IQaUser,
} from '../../../../lib/api/tenderQa.types';
import {
  CLARIFICATION_FIELDS,
  clarificationValuesFrom,
  describeClarificationChanges,
  diffClarification,
  type IClarificationValues,
} from './clarificationFormUtils';
import { ClarificationLinksEditor, type ILinkDraft } from './ClarificationLinksEditor';
import { ConflictMine } from './ConflictMine';
import { useQaCssVars } from './hooks/useQaCssVars';
import { QaBlock } from './QaBlock';
import { QuestionFromClarificationModal } from './QuestionFromClarificationModal';
import { QA_CONFLICT_MESSAGE } from './qaFormat';
import { CLARIFICATION_KIND_META, EXEC_STATUS_META } from './statusMeta';
import styles from './qa.module.css';
import pageStyles from './qaPage.module.css';

interface IClarificationPanelProps {
  tenderNumber: string;
  /** Состояние формы берётся один раз: компонент создаётся заново по key = id уточнения. */
  clarification: IQaClarification;
  me: IQaMe;
  users: IQaUser[];
  questions: IQaQuestionItem[];
  /** Известные разделы (подсказки). */
  sections: string[];
  /** «← К списку» (на узком экране карточка закрывает список); null — кнопка не нужна. */
  onBack: (() => void) | null;
  /** Уточнение удалено — закрыть карточку. */
  onDeleted: () => void;
  /** Данные изменились — перечитать уточнения и вопросы. */
  onChanged: () => void;
}

const execOptions = (Object.keys(EXEC_STATUS_META) as Array<keyof typeof EXEC_STATUS_META>).map((k) => ({
  value: k,
  label: EXEC_STATUS_META[k].label,
}));

const linksFrom = (c: IQaClarification | null): ILinkDraft[] =>
  (c?.links ?? []).map((l) => ({ key: l.id, question_id: l.question_id, answer_id: l.answer_id }));

/** Карточка уточнения справа от списка (или вместо него на узком экране). */
export const ClarificationPanel: FC<IClarificationPanelProps> = ({
  tenderNumber,
  clarification,
  me,
  users,
  questions,
  sections,
  onBack,
  onDeleted,
  onChanged,
}) => {
  const { message } = App.useApp();
  const cssVars = useQaCssVars();
  const [base, setBase] = useState<IQaClarification>(clarification);
  const [values, setValues] = useState<IClarificationValues>(() => clarificationValuesFrom(clarification));
  const [links, setLinks] = useState<ILinkDraft[]>(() => linksFrom(clarification));
  const [mine, setMine] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [questionOpen, setQuestionOpen] = useState(false);

  const set = <K extends keyof IClarificationValues>(key: K, value: IClarificationValues[K]) =>
    setValues((prev) => ({ ...prev, [key]: value }));

  const sectionOptions = useMemo(() => sections.map((value) => ({ value })), [sections]);
  const userOptions = useMemo(() => users.map((u) => ({ value: u.id, label: u.full_name })), [users]);
  const canDelete = me.is_coordinator || base.created_by === me.user_id;

  const adoptConflict = (current: IQaClarification, mineText: string) => {
    message.warning(QA_CONFLICT_MESSAGE);
    setMine(mineText || null);
    setBase(current);
    setValues(clarificationValuesFrom(current));
    setLinks(linksFrom(current));
    onChanged();
  };

  const handleSave = async () => {
    if (!values.section.trim()) {
      message.warning('Укажите раздел');
      return;
    }
    setSaving(true);
    try {
      const fields = diffClarification(values, clarificationValuesFrom(base));
      if (Object.keys(fields).length === 0) {
        message.info('Нет изменений');
        return;
      }
      const saved = await patchQaClarification(tenderNumber, base.id, base.row_version, fields);
      setBase(saved);
      setValues(clarificationValuesFrom(saved));
      onChanged();
      message.success('Сохранено');
    } catch (err) {
      const current = getQaConflict<IQaClarification>(err);
      if (current) adoptConflict(current, describeClarificationChanges(values, clarificationValuesFrom(base)));
      else message.error(getQaErrorInfo(err).message);
    } finally {
      setSaving(false);
    }
  };

  const handleSaveLinks = async () => {
    setSaving(true);
    try {
      const saved = await replaceQaClarificationLinks(
        tenderNumber,
        base.id,
        links
          .filter((l) => l.question_id)
          .map((l) => ({ question_id: l.question_id ?? '', answer_id: l.answer_id })),
      );
      setBase(saved);
      setLinks(linksFrom(saved));
      onChanged();
      message.success('Связи сохранены');
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    try {
      await deleteQaClarification(tenderNumber, base.id, base.row_version);
      onChanged();
      onDeleted();
    } catch (err) {
      const current = getQaConflict<IQaClarification>(err);
      if (current) adoptConflict(current, '');
      else message.error(getQaErrorInfo(err).message);
    }
  };

  return (
    <div className={styles.panelScope} style={cssVars}>
      <div className={pageStyles.panelHead}>
        {onBack ? (
          <Button icon={<LeftOutlined />} onClick={onBack}>
            К списку
          </Button>
        ) : null}
        <div className={pageStyles.panelTitle}>
          <span>Уточнение У-{base.seq}</span>
          <Tag color={CLARIFICATION_KIND_META[base.kind].color}>{CLARIFICATION_KIND_META[base.kind].label}</Tag>
        </div>
      </div>
      <div className={styles.panelBody}>
        {mine ? <ConflictMine text={mine} onDismiss={() => setMine(null)} /> : null}

        <Form layout="vertical" className={styles.form}>
          <Form.Item label="Раздел" required>
            <AutoComplete
              value={values.section}
              options={sectionOptions}
              onChange={(v) => set('section', v ?? '')}
              filterOption={(input, option) => (option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
              allowClear
              placeholder="Раздел"
            />
          </Form.Item>

          {CLARIFICATION_FIELDS[values.kind].map((def) => (
            <Form.Item key={def.key} label={def.label}>
              {def.multiline ? (
                <Input.TextArea
                  value={String(values[def.key] ?? '')}
                  onChange={(e) => set(def.key, e.target.value as never)}
                  autoSize={{ minRows: 2, maxRows: 12 }}
                  maxLength={32000}
                  allowClear
                />
              ) : (
                <Input
                  value={String(values[def.key] ?? '')}
                  onChange={(e) => set(def.key, e.target.value as never)}
                  allowClear
                  maxLength={1000}
                />
              )}
            </Form.Item>
          ))}

          <div className={styles.formGrid}>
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
            <Form.Item label="Статус выполнения">
              <Select value={values.exec_status} options={execOptions} onChange={(v) => set('exec_status', v)} />
            </Form.Item>
          </div>

          <Form.Item label="Комментарий">
            <Input.TextArea
              value={values.note}
              onChange={(e) => set('note', e.target.value)}
              autoSize={{ minRows: 2, maxRows: 8 }}
              maxLength={10000}
              allowClear
            />
          </Form.Item>

          <div className={styles.formFooter}>
            <Space wrap>
              <Button type="primary" loading={saving} onClick={() => void handleSave()}>
                Сохранить
              </Button>
              {canDelete ? (
                <Popconfirm
                  title="Удалить уточнение?"
                  okText="Удалить"
                  cancelText="Отмена"
                  onConfirm={() => handleDelete()}
                >
                  <Button danger>Удалить</Button>
                </Popconfirm>
              ) : null}
            </Space>
          </div>
        </Form>

        <QaBlock
          title="Связанные вопросы"
          extra={<Button onClick={() => setQuestionOpen(true)}>Создать связанный вопрос</Button>}
        >
          <div className={styles.blockBody}>
            <ClarificationLinksEditor
              tenderNumber={tenderNumber}
              questions={questions}
              value={links}
              onChange={setLinks}
            />
            <div>
              <Button loading={saving} onClick={() => void handleSaveLinks()}>
                Сохранить связи
              </Button>
            </div>
          </div>
        </QaBlock>
      </div>

      <QuestionFromClarificationModal
        open={questionOpen}
        tenderNumber={tenderNumber}
        clarification={base}
        users={users}
        questions={questions}
        onCreated={(updated) => {
          setBase(updated);
          setLinks(linksFrom(updated));
          setQuestionOpen(false);
          message.success('Вопрос создан и связан с уточнением');
          onChanged();
        }}
        onClose={() => setQuestionOpen(false)}
      />
    </div>
  );
};
