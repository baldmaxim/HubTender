import { FC, useMemo } from 'react';
import { Alert, Button, Skeleton, Tag } from 'antd';
import { ArrowRightOutlined } from '@ant-design/icons';
import { useQaCssVars } from './hooks/useQaCssVars';
import { useTenderQaAnchor } from './hooks/useTenderQaAnchor';
import { useTenderQaClarifications } from './hooks/useTenderQaClarifications';
import { useTenderQaQuestions } from './hooks/useTenderQaQuestions';
import { QA_NO_ACCESS_TEXT, QUESTION_STATUS_META, QUESTION_STATUS_ORDER } from './statusMeta';
import pageStyles from './qaPage.module.css';

interface ITenderQaSummaryProps {
  /** id строки «Перечня тендеров» — по нему сервер определяет номер тендера. */
  registryId: string;
  /** Открыть страницу «Вопросы и уточнения» этого тендера. */
  onOpen: (tenderNumber: string) => void;
}

/** Краткая сводка «Вопросов и уточнений» в карточке тендера: числа по статусам и переход на страницу раздела. */
export const TenderQaSummary: FC<ITenderQaSummaryProps> = ({ registryId, onOpen }) => {
  const cssVars = useQaCssVars();
  const access = useTenderQaAnchor(registryId);
  const tenderNumber = access.anchor?.tender_number ?? null;
  const allowed = access.me?.is_participant === true ? tenderNumber : null;
  const questions = useTenderQaQuestions(allowed);
  const clarifications = useTenderQaClarifications(allowed);

  const counts = useMemo(() => {
    const map = new Map<string, number>();
    (questions.data ?? []).forEach((q) => map.set(q.status, (map.get(q.status) ?? 0) + 1));
    return map;
  }, [questions.data]);

  if (access.loading && !access.anchor) return <Skeleton active paragraph={{ rows: 2 }} />;

  if (access.error && !access.anchor) {
    return <Alert type="info" showIcon message="Раздел недоступен" description={access.error.message} />;
  }
  if (!tenderNumber || !access.me?.is_participant) {
    return <Alert type="warning" showIcon message={QA_NO_ACCESS_TEXT} />;
  }

  const total = questions.data?.length ?? 0;
  return (
    <div className={pageStyles.summary} style={cssVars}>
      <div className={pageStyles.summaryRow}>
        <strong>Вопросы{questions.data ? `: ${total}` : ''}</strong>
        {questions.loading && !questions.data ? <Skeleton.Button active size="small" /> : null}
        {QUESTION_STATUS_ORDER.filter((s) => counts.get(s)).map((s) => (
          <Tag key={s} color={QUESTION_STATUS_META[s].color}>
            {QUESTION_STATUS_META[s].label}: {counts.get(s)}
          </Tag>
        ))}
        {questions.data && total === 0 ? <span className={pageStyles.summaryMuted}>пока нет</span> : null}
      </div>
      <div className={pageStyles.summaryRow}>
        <strong>Уточнения по ТЗ{clarifications.data ? `: ${clarifications.data.length}` : ''}</strong>
      </div>
      <div>
        <Button type="primary" icon={<ArrowRightOutlined />} onClick={() => onOpen(tenderNumber)}>
          Открыть раздел
        </Button>
      </div>
    </div>
  );
};
