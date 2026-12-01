import { FC, useCallback, useEffect, useRef, useState } from 'react';
import { Alert, Skeleton } from 'antd';
import { updateQaDecision } from '../../../../lib/api/tenderQa';
import type { IQaDecisionPatch, IQaMe, IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { ConflictMine } from './ConflictMine';
import { useQuestionMutate } from './hooks/useQuestionMutate';
import { useTenderQaQuestion } from './hooks/useTenderQaQuestion';
import { QuestionDecisionBlock } from './QuestionDecisionBlock';
import { QuestionExpandedAnswer } from './QuestionExpandedAnswer';
import { QuestionExpandedText } from './QuestionExpandedText';
import { getQuestionPermissions } from './questionRules';
import styles from './qaQuestions.module.css';

interface IQuestionExpandedProps {
  tenderNumber: string;
  /** Строка списка: источник прав и row_version, пока карточка не загружена. */
  question: IQaQuestionItem;
  me: IQaMe;
  /** Данные вопроса изменились — обновить список. */
  onChanged: () => void;
}

/** Раскрытие строки: вопрос → ответ заказчика → решение СУ-10 (необязательное). Карточка грузится при раскрытии. */
export const QuestionExpanded: FC<IQuestionExpandedProps> = ({ tenderNumber, question, me, onChanged }) => {
  const { data: card, loading, error, reload } = useTenderQaQuestion(tenderNumber, question.id);
  const [mine, setMine] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const handledVersion = useRef(question.row_version);

  const refresh = useCallback(async () => {
    await reload();
    onChanged();
  }, [reload, onChanged]);
  const mutate = useQuestionMutate(refresh, setMine);

  // Вопрос изменили снаружи (меню «…», Drawer): список обновился — перечитываем карточку.
  useEffect(() => {
    if (handledVersion.current === question.row_version) return;
    handledVersion.current = question.row_version;
    if (card && card.row_version !== question.row_version) void reload();
  }, [question.row_version, card, reload]);

  const current = card ?? question;
  const perms = getQuestionPermissions(current, me);
  const rowVersion = current.row_version;
  const canAnswer =
    current.direction === 'outgoing' && current.status !== 'closed' && current.status !== 'withdrawn';

  const handleSave = async (patch: IQaDecisionPatch, mineText: string): Promise<boolean> => {
    setBusy(true);
    const ok = await mutate(() => updateQaDecision(tenderNumber, question.id, rowVersion, patch), mineText);
    setBusy(false);
    return ok;
  };

  const decisionKey = `${current.decision_text ?? ''}|${current.accounted_in_calc}|${current.accounted_note ?? ''}|${current.acknowledged}`;

  return (
    <div className={styles.expanded}>
      {mine ? <ConflictMine text={mine} onDismiss={() => setMine(null)} /> : null}
      {error && !card ? <Alert type="warning" showIcon message="Не удалось загрузить вопрос" description={error.message} /> : null}
      <QuestionExpandedText
        tenderNumber={tenderNumber}
        question={current}
        attachments={card ? card.attachments : null}
        perms={perms}
        rowVersion={rowVersion}
        busy={busy}
        mutate={mutate}
        onAttachmentsChanged={() => void refresh()}
      />
      {loading && !card ? (
        <Skeleton active paragraph={{ rows: 2 }} />
      ) : card ? (
        <QuestionExpandedAnswer
          tenderNumber={tenderNumber}
          questionId={card.id}
          answers={card.answers}
          canAnswer={canAnswer}
          canDeleteAttachment={perms.canDeleteAttachment}
          refresh={refresh}
        />
      ) : null}
      <QuestionDecisionBlock
        key={decisionKey}
        question={current}
        canDecide={perms.canDecide}
        busy={busy}
        onSave={handleSave}
      />
    </div>
  );
};
