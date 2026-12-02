import { FC, useRef, useState } from 'react';
import { Button, Result, Skeleton, Space } from 'antd';
import { EditOutlined, FileAddOutlined } from '@ant-design/icons';
import {
  createQaQuestionVersion,
  patchQaQuestion,
} from '../../../../lib/api/tenderQa';
import type { IQaMe, IQaQuestionItem, IQaUser } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { AttachmentUpload } from './AttachmentUpload';
import { useQaCssVars } from './hooks/useQaCssVars';
import { useTenderQaQuestion } from './hooks/useTenderQaQuestion';
import { QaBlock } from './QaBlock';
import { QuestionAnswersBlock } from './QuestionAnswersBlock';
import { QuestionForm, type QuestionFormMode } from './QuestionForm';
import { QuestionInfoBlock } from './QuestionInfoBlock';
import {
  QuestionAuditBlock,
  QuestionClarificationsBlock,
  QuestionPackagesBlock,
} from './QuestionMetaBlocks';
import { getQuestionPermissions } from './questionRules';
import styles from './qa.module.css';

interface IQuestionPanelProps {
  tenderNumber: string;
  questionId: string;
  me: IQaMe;
  users: IQaUser[];
  /** Все вопросы тендера (для выбора исходного вопроса и подписи родителя). */
  questions: IQaQuestionItem[];
  /** С чего начать: просмотр, правка полей или новая версия (из меню «…» строки). */
  initialMode?: QuestionFormMode | 'view';
  /** Данные вопроса изменились — обновить список. */
  onChanged: () => void;
}

/**
 * «Подробнее» (внутри Drawer): реквизиты, версии, история ответов с источниками, пакеты, связанные уточнения,
 * вложения, журнал, правка полей и новая версия. Ответ и решение — в раскрытой строке списка.
 * Состояние сбрасывается по key.
 */
export const QuestionPanel: FC<IQuestionPanelProps> = ({
  tenderNumber,
  questionId,
  me,
  users,
  questions,
  initialMode = 'view',
  onChanged,
}) => {
  const cssVars = useQaCssVars();
  const { data: card, loading, error, reload } = useTenderQaQuestion(tenderNumber, questionId);
  const [mode, setMode] = useState<QuestionFormMode | 'view'>(initialMode);
  const editScopeRef = useRef<HTMLDivElement>(null);

  const perms = card ? getQuestionPermissions(card, me) : null;
  // Файлы добавляются, вставляются (Ctrl+V) и удаляются только в режиме правки вопроса без ответа.
  const filesEditable = mode === 'edit' && Boolean(perms?.canEditExternal);

  const refresh = async () => {
    await reload();
    onChanged();
  };

  const afterForm = async () => {
    setMode('view');
    await refresh();
  };

  return (
    <div className={styles.panelScope} style={cssVars}>
      {loading && !card ? <Skeleton active paragraph={{ rows: 8 }} /> : null}
      {error && !card ? (
        <Result status="warning" title="Не удалось загрузить вопрос" subTitle={error.message} />
      ) : null}

      {card && perms ? (
        <div className={styles.panelBody}>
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
                    Перезадать вопрос
                  </Button>
                ) : null}
              </Space>
            </>
          ) : null}

          {mode === 'edit' || mode === 'version' ? (
            <div ref={editScopeRef} className={styles.panelBody}>
              <QaBlock title={mode === 'edit' ? 'Редактирование' : 'Перезадать вопрос'}>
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
              {filesEditable ? (
                <QaBlock title={`Вложения (${card.attachments?.length ?? 0})`}>
                  <AttachmentList
                    tenderNumber={tenderNumber}
                    items={card.attachments ?? []}
                    canDelete={perms.canDeleteAttachment}
                    onDeleted={() => void refresh()}
                  />
                  <AttachmentUpload
                    tenderNumber={tenderNumber}
                    ownerType="question"
                    ownerId={card.id}
                    showExternal
                    pasteScopeRef={editScopeRef}
                    onUploaded={() => void refresh()}
                  />
                </QaBlock>
              ) : null}
            </div>
          ) : (
            <QaBlock title="Вопрос">
              <QuestionInfoBlock card={card} questions={questions} />
            </QaBlock>
          )}

          <QaBlock title="История ответов">
            <QuestionAnswersBlock
              tenderNumber={tenderNumber}
              answers={card.answers ?? []}
              canDeleteAttachment={perms.canDeleteAttachment}
              onChanged={() => void refresh()}
            />
          </QaBlock>

          <QaBlock title="Пакеты">
            <QuestionPackagesBlock packages={card.packages ?? []} />
          </QaBlock>

          <QaBlock title="Связанные уточнения">
            <QuestionClarificationsBlock items={card.clarifications ?? []} />
          </QaBlock>

          {filesEditable ? null : (
            <QaBlock title={`Вложения (${card.attachments?.length ?? 0})`}>
              <AttachmentList tenderNumber={tenderNumber} items={card.attachments ?? []} />
            </QaBlock>
          )}

          <QaBlock title="Журнал">
            <QuestionAuditBlock items={card.audit ?? []} />
          </QaBlock>
        </div>
      ) : null}
    </div>
  );
};
