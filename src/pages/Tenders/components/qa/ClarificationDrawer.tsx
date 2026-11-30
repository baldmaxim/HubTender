import { FC, useEffect, useMemo, useState } from 'react';
import { App, AutoComplete, Button, Drawer, Form, Input, Popconfirm, Radio, Select, Space } from 'antd';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import {
  createQaClarification,
  createQaQuestionFromClarification,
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
  EMPTY_CLARIFICATION_VALUES,
  clarificationValuesFrom,
  describeClarificationChanges,
  diffClarification,
  filledClarification,
  type IClarificationValues,
} from './clarificationFormUtils';
import { ClarificationLinksEditor, type ILinkDraft } from './ClarificationLinksEditor';
import { ConflictMine } from './ConflictMine';
import { useQaCssVars } from './hooks/useQaCssVars';
import { QaBlock } from './QaBlock';
import { QuestionCreateDrawer } from './QuestionCreateDrawer';
import { QA_CONFLICT_MESSAGE } from './qaFormat';
import { CLARIFICATION_KIND_META, EXEC_STATUS_META } from './statusMeta';
import styles from './qa.module.css';

interface IClarificationDrawerProps {
  open: boolean;
  tenderNumber: string;
  /** null — создание нового уточнения. */
  clarification: IQaClarification | null;
  me: IQaMe;
  users: IQaUser[];
  questions: IQaQuestionItem[];
  /** Известные разделы (подсказки). */
  sections: string[];
  onClose: () => void;
  /** Данные изменились — перечитать уточнения и вопросы. */
  onChanged: () => void;
}

const execOptions = (Object.keys(EXEC_STATUS_META) as Array<keyof typeof EXEC_STATUS_META>).map((k) => ({
  value: k,
  label: EXEC_STATUS_META[k].label,
}));

const linksFrom = (c: IQaClarification | null): ILinkDraft[] =>
  (c?.links ?? []).map((l) => ({ key: l.id, question_id: l.question_id, answer_id: l.answer_id }));

export const ClarificationDrawer: FC<IClarificationDrawerProps> = ({
  open,
  tenderNumber,
  clarification,
  me,
  users,
  questions,
  sections,
  onClose,
  onChanged,
}) => {
  const { message } = App.useApp();
  const { isMobile } = useIsMobile();
  const cssVars = useQaCssVars();
  const [base, setBase] = useState<IQaClarification | null>(clarification);
  const [values, setValues] = useState<IClarificationValues>(EMPTY_CLARIFICATION_VALUES);
  const [links, setLinks] = useState<ILinkDraft[]>([]);
  const [mine, setMine] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [questionOpen, setQuestionOpen] = useState(false);

  useEffect(() => {
    if (!open) return;
    setBase(clarification);
    setValues(clarification ? clarificationValuesFrom(clarification) : EMPTY_CLARIFICATION_VALUES);
    setLinks(linksFrom(clarification));
    setMine(null);
  }, [open, clarification]);

  const set = <K extends keyof IClarificationValues>(key: K, value: IClarificationValues[K]) =>
    setValues((prev) => ({ ...prev, [key]: value }));

  const sectionOptions = useMemo(() => sections.map((value) => ({ value })), [sections]);
  const userOptions = useMemo(() => users.map((u) => ({ value: u.id, label: u.full_name })), [users]);
  const canDelete = base !== null && (me.is_coordinator || base.created_by === me.user_id);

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
      if (!base) {
        await createQaClarification(tenderNumber, filledClarification(values));
        onChanged();
        onClose();
        return;
      }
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
      if (current && base) adoptConflict(current, describeClarificationChanges(values, clarificationValuesFrom(base)));
      else message.error(getQaErrorInfo(err).message);
    } finally {
      setSaving(false);
    }
  };

  const handleSaveLinks = async () => {
    if (!base) return;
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
    if (!base) return;
    try {
      await deleteQaClarification(tenderNumber, base.id, base.row_version);
      onChanged();
      onClose();
    } catch (err) {
      const current = getQaConflict<IQaClarification>(err);
      if (current) adoptConflict(current, '');
      else message.error(getQaErrorInfo(err).message);
    }
  };

  const title = base ? `Уточнение У-${base.seq}` : 'Новое уточнение';

  return (
    <Drawer open={open} onClose={onClose} width={isMobile ? '100%' : 720} title={title} destroyOnHidden>
      <div className={styles.drawerScope} style={cssVars}>
        <div className={styles.drawerBody}>
          {mine ? <ConflictMine text={mine} onDismiss={() => setMine(null)} /> : null}

          <Form layout="vertical" className={styles.form}>
            {!base ? (
              <Form.Item label="Вид">
                <Radio.Group
                  value={values.kind}
                  onChange={(e) => set('kind', e.target.value)}
                  options={(Object.keys(CLARIFICATION_KIND_META) as Array<keyof typeof CLARIFICATION_KIND_META>).map(
                    (k) => ({ value: k, label: CLARIFICATION_KIND_META[k].label }),
                  )}
                />
              </Form.Item>
            ) : null}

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
                  {base ? 'Сохранить' : 'Создать'}
                </Button>
                <Button onClick={onClose} disabled={saving}>
                  Закрыть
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

          {base ? (
            <QaBlock
              title="Связанные вопросы"
              extra={
                <Button onClick={() => setQuestionOpen(true)}>Создать связанный вопрос</Button>
              }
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
          ) : null}
        </div>
      </div>

      {base ? (
        <QuestionCreateDrawer
          open={questionOpen}
          title={`Вопрос по уточнению У-${base.seq}`}
          tenderNumber={tenderNumber}
          users={users}
          questions={questions}
          allowParent={false}
          allowSubmit={false}
          initialValues={{ section: base.section, responsible_id: base.responsible_id }}
          onCreate={async ({ fields }) => {
            const res = await createQaQuestionFromClarification(tenderNumber, base.id, {
              ...fields,
              text: fields.text ?? '',
            });
            setBase(res.clarification);
            setLinks(linksFrom(res.clarification));
            return res.question;
          }}
          onCreated={() => {
            setQuestionOpen(false);
            message.success('Вопрос создан и связан с уточнением');
            onChanged();
          }}
          onClose={() => setQuestionOpen(false)}
        />
      ) : null}
    </Drawer>
  );
};
