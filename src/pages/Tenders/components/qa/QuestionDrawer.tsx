import { FC, useEffect, useState } from 'react';
import { App, Button, Drawer, Result, Skeleton, Space, Tag } from 'antd';
import { EditOutlined, FileAddOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import {
  createQaQuestionVersion,
  getQaConflict,
  getQaErrorInfo,
  patchQaQuestion,
  runQaQuestionAction,
  updateQaDecision,
} from '../../../../lib/api/tenderQa';
import type {
  IQaDecisionPatch,
  IQaMe,
  IQaQuestionItem,
  IQaUser,
  QaQuestionAction,
} from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { AttachmentUpload } from './AttachmentUpload';
import { ConflictMine } from './ConflictMine';
import { useQaCssVars } from './hooks/useQaCssVars';
import { useTenderQaQuestion } from './hooks/useTenderQaQuestion';
import { QaBlock } from './QaBlock';
import { QuestionActions } from './QuestionActions';
import { QuestionAnswersBlock } from './QuestionAnswersBlock';
import { QuestionDecisionBlock } from './QuestionDecisionBlock';
import { QuestionForm, type QuestionFormMode } from './QuestionForm';
import { QuestionInfoBlock } from './QuestionInfoBlock';
import {
  QuestionAuditBlock,
  QuestionClarificationsBlock,
  QuestionPackagesBlock,
} from './QuestionMetaBlocks';
import { QA_CONFLICT_MESSAGE } from './qaFormat';
import { getQuestionPermissions } from './questionRules';
import { QUESTION_STATUS_META } from './statusMeta';
import styles from './qa.module.css';

const CLOSE_HINT = 'Для закрытия укажите принятое решение или отметьте «Принято к сведению»';

interface IQuestionDrawerProps {
  open: boolean;
  tenderNumber: string;
  questionId: string | null;
  me: IQaMe;
  users: IQaUser[];
  /** Все вопросы тендера (для выбора исходного вопроса и подписи родителя). */
  questions: IQaQuestionItem[];
  onClose: () => void;
  /** Данные вопроса изменились — обновить список. */
  onChanged: () => void;
}

export const QuestionDrawer: FC<IQuestionDrawerProps> = ({
  open,
  tenderNumber,
  questionId,
  me,
  users,
  questions,
  onClose,
  onChanged,
}) => {
  const { message } = App.useApp();
  const { isMobile } = useIsMobile();
  const cssVars = useQaCssVars();
  const { data: card, loading, error, reload } = useTenderQaQuestion(tenderNumber, open ? questionId : null);
  const [mode, setMode] = useState<QuestionFormMode | 'view'>('view');
  const [mine, setMine] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setMode('view');
    setMine(null);
  }, [questionId, open]);

  const perms = card ? getQuestionPermissions(card, me) : null;

  /** Общий каркас мутации: успех → обновить карточку и список; 409 QA_CONFLICT → актуальная версия + «Ваш вариант». */
  const mutate = async (run: () => Promise<unknown>, mineText?: string): Promise<boolean> => {
    try {
      await run();
      await refresh();
      return true;
    } catch (err) {
      if (getQaConflict<IQaQuestionItem>(err)) {
        message.warning(QA_CONFLICT_MESSAGE);
        if (mineText) setMine(mineText);
        await refresh();
      } else {
        message.error(getQaErrorInfo(err).message);
      }
      return false;
    }
  };

  const handleAction = async (action: QaQuestionAction, reason?: string) => {
    if (!card) return;
    if (action === 'close' && !(card.decision_text ?? '').trim() && !card.acknowledged) {
      message.warning(CLOSE_HINT);
      return;
    }
    setBusy(true);
    await mutate(() => runQaQuestionAction(tenderNumber, card.id, card.row_version, action, reason));
    setBusy(false);
  };

  const handleDecision = (patch: IQaDecisionPatch, mineText: string) =>
    mutate(() => updateQaDecision(tenderNumber, card?.id ?? '', card?.row_version ?? 0, patch), mineText);

  const title = card ? (
    <Space wrap>
      <span>В-{card.seq}</span>
      <Tag color={QUESTION_STATUS_META[card.status].color}>{QUESTION_STATUS_META[card.status].label}</Tag>
      {card.is_legacy ? <Tag>перенос</Tag> : null}
    </Space>
  ) : (
    'Вопрос'
  );

  const refresh = async () => {
    await reload();
    onChanged();
  };

  const afterForm = async () => {
    setMode('view');
    await refresh();
  };

  return (
    <Drawer open={open} onClose={onClose} width={isMobile ? '100%' : 720} title={title} destroyOnHidden>
      <div className={styles.drawerScope} style={cssVars}>
        {loading && !card ? <Skeleton active paragraph={{ rows: 8 }} /> : null}
        {error && !card ? (
          <Result status="warning" title="Не удалось загрузить вопрос" subTitle={error.message} />
        ) : null}

        {card && perms ? (
          <div className={styles.drawerBody}>
            {mine ? <ConflictMine text={mine} onDismiss={() => setMine(null)} /> : null}

            {mode === 'view' ? (
              <>
                <Space wrap>
                  {perms.canEdit ? (
                    <Button icon={<EditOutlined />} onClick={() => setMode('edit')}>
                      Редактировать
                    </Button>
                  ) : null}
                  {perms.canNewVersion ? (
                    <Button icon={<FileAddOutlined />} onClick={() => setMode('version')}>
                      Уточнить вопрос (новая версия)
                    </Button>
                  ) : null}
                </Space>
                <QuestionActions actions={perms.actions} busy={busy} onAction={handleAction} />
              </>
            ) : null}

            {mode === 'edit' || mode === 'version' ? (
              <QaBlock title={mode === 'edit' ? 'Редактирование' : 'Уточнить вопрос (новая версия)'}>
                <QuestionForm
                  key={`${mode}-${card.id}`}
                  mode={mode}
                  tenderNumber={tenderNumber}
                  base={card}
                  users={users}
                  questions={questions}
                  canEditExternal={perms.canEditExternal}
                  onSubmit={({ fields }, base) =>
                    mode === 'edit'
                      ? patchQaQuestion(tenderNumber, card.id, base?.row_version ?? card.row_version, fields)
                      : createQaQuestionVersion(tenderNumber, card.id, base?.row_version ?? card.row_version, {
                          text: fields.text ?? card.text,
                          ...fields,
                        })
                  }
                  onDone={() => void afterForm()}
                  onCancel={() => setMode('view')}
                  onConflict={() => void refresh()}
                />
              </QaBlock>
            ) : (
              <QaBlock title="Вопрос">
                <QuestionInfoBlock card={card} questions={questions} />
              </QaBlock>
            )}

            <QaBlock title="Официальные ответы">
              <QuestionAnswersBlock
                tenderNumber={tenderNumber}
                answers={card.answers ?? []}
                canDeleteAttachment={perms.canDeleteAttachment}
                onChanged={() => void refresh()}
              />
            </QaBlock>

            <QaBlock title="Принятое решение СУ-10">
              <QuestionDecisionBlock
                key={card.row_version}
                question={card}
                canDecide={perms.canDecide}
                onSave={handleDecision}
              />
            </QaBlock>

            <QaBlock title="Пакеты">
              <QuestionPackagesBlock packages={card.packages ?? []} />
            </QaBlock>

            <QaBlock title="Связанные уточнения">
              <QuestionClarificationsBlock items={card.clarifications ?? []} />
            </QaBlock>

            <QaBlock title={`Вложения (${card.attachments?.length ?? 0})`}>
              <AttachmentList
                tenderNumber={tenderNumber}
                items={card.attachments ?? []}
                canDelete={perms.canDeleteAttachment}
                onDeleted={() => void refresh()}
              />
              {card.status !== 'withdrawn' ? (
                <AttachmentUpload
                  tenderNumber={tenderNumber}
                  ownerType="question"
                  ownerId={card.id}
                  showExternal
                  onUploaded={() => void refresh()}
                />
              ) : null}
            </QaBlock>

            <QaBlock title="Журнал">
              <QuestionAuditBlock items={card.audit ?? []} />
            </QaBlock>
          </div>
        ) : null}
      </div>
    </Drawer>
  );
};
