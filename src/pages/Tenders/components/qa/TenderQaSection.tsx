import { FC, useEffect, useMemo, useRef, useState } from 'react';
import { Alert, App, Button, Result, Segmented, Spin } from 'antd';
import { PlusOutlined } from '@ant-design/icons';
import { createQaQuestion } from '../../../../lib/api/tenderQa';
import type { IQaAnchor, IQaClarification } from '../../../../lib/api/tenderQa.types';
import { ClarificationDrawer } from './ClarificationDrawer';
import { ClarificationsView } from './ClarificationsView';
import { useQaCssVars } from './hooks/useQaCssVars';
import { useTenderQaAnchor } from './hooks/useTenderQaAnchor';
import { useTenderQaClarifications } from './hooks/useTenderQaClarifications';
import { useTenderQaQuestions } from './hooks/useTenderQaQuestions';
import { useTenderQaUsers } from './hooks/useTenderQaUsers';
import { QuestionCreateDrawer } from './QuestionCreateDrawer';
import { QuestionDrawer } from './QuestionDrawer';
import { QuestionsView } from './QuestionsView';
import type { IQaSectionContext, ITenderQaSectionProps } from './qaSectionTypes';
import { QA_NO_ACCESS_TEXT, SECTION_SUGGESTIONS } from './statusMeta';
import styles from './qa.module.css';

const SEGMENT_QUESTIONS = 'questions';
const SEGMENT_CLARIFICATIONS = 'clarifications';

/** Корень раздела «Вопросы и уточнения» в карточке тендера. */
export const TenderQaSection: FC<ITenderQaSectionProps> = ({
  registryId,
  tenderNumber: tenderNumberProp,
  tenderMeta,
  initialSegment,
  renderToolbarActions,
  extraSegments,
}) => {
  const { message } = App.useApp();
  const cssVars = useQaCssVars();
  const directAnchor = useMemo<IQaAnchor | null>(
    () =>
      tenderNumberProp
        ? {
            tender_number: tenderNumberProp,
            title: tenderMeta?.title ?? '',
            client_name: tenderMeta?.clientName ?? '',
            object_address: null,
            has_calc_tender: tenderMeta ? tenderMeta.calcTenderId !== null : true,
            calc_tender_id: tenderMeta?.calcTenderId ?? null,
          }
        : null,
    [tenderNumberProp, tenderMeta],
  );
  const access = useTenderQaAnchor(registryId ?? null, directAnchor);
  const tenderNumber = access.anchor?.tender_number ?? null;
  const allowed = access.me?.is_participant === true ? tenderNumber : null;

  const questions = useTenderQaQuestions(allowed);
  const clarifications = useTenderQaClarifications(allowed);
  const users = useTenderQaUsers(allowed);

  const [segment, setSegment] = useState<string>(initialSegment ?? SEGMENT_QUESTIONS);
  const segmentsRef = useRef<HTMLDivElement>(null);
  const [openQuestionId, setOpenQuestionId] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [clarTarget, setClarTarget] = useState<{ open: boolean; item: IQaClarification | null }>({
    open: false,
    item: null,
  });

  // Узкий экран: выбранный сегмент прокручиваем в видимую область самой полосы (страницу не двигаем).
  useEffect(() => {
    const box = segmentsRef.current;
    const item = box?.querySelector<HTMLElement>('.ant-segmented-item-selected');
    if (!box || !item) return;
    const left = item.getBoundingClientRect().left - box.getBoundingClientRect().left + box.scrollLeft;
    if (left < box.scrollLeft) box.scrollLeft = left;
    else if (left + item.offsetWidth > box.scrollLeft + box.clientWidth) {
      box.scrollLeft = left + item.offsetWidth - box.clientWidth;
    }
  }, [segment, access.anchor]);

  const questionItems = useMemo(() => questions.data ?? [], [questions.data]);
  const clarificationItems = useMemo(() => clarifications.data ?? [], [clarifications.data]);
  const userItems = useMemo(() => users.data ?? [], [users.data]);

  const sectionNames = useMemo(() => {
    const seen = new Set<string>(SECTION_SUGGESTIONS);
    questionItems.forEach((q) => q.section?.trim() && seen.add(q.section.trim()));
    clarificationItems.forEach((c) => c.section.trim() && seen.add(c.section.trim()));
    return Array.from(seen);
  }, [questionItems, clarificationItems]);

  if (access.loading && !access.anchor) {
    return (
      <div className={styles.center} style={cssVars}>
        <Spin />
      </div>
    );
  }

  if (access.error && !access.anchor) {
    const { status, message: text } = access.error;
    if (status === 403) return <Result status="403" title={QA_NO_ACCESS_TEXT} subTitle={text} />;
    if (status === 404) return <Result status="info" title="Раздел недоступен" subTitle={text} />;
    return (
      <Result
        status="error"
        title="Не удалось открыть раздел"
        subTitle={text}
        extra={<Button onClick={() => window.location.reload()}>Обновить страницу</Button>}
      />
    );
  }

  const me = access.me;
  if (access.anchor && !access.loading && (!me || !me.is_participant)) {
    if (access.error && access.error.status !== 403) {
      return (
        <Result
          status="error"
          title="Не удалось проверить доступ"
          subTitle={access.error.message}
          extra={<Button onClick={() => window.location.reload()}>Обновить страницу</Button>}
        />
      );
    }
    return (
      <Result
        status="403"
        title={QA_NO_ACCESS_TEXT}
        subTitle={access.error?.message ?? 'У вас нет доступа к разделу «Вопросы и уточнения»'}
      />
    );
  }

  if (!access.anchor || !me || !tenderNumber) {
    return (
      <div className={styles.center} style={cssVars}>
        <Spin />
      </div>
    );
  }

  const ctx: IQaSectionContext = {
    tenderNumber,
    anchor: access.anchor,
    me,
    isCoordinator: me.is_coordinator,
    questions: questionItems,
    reloadQuestions: questions.reload,
    reloadClarifications: clarifications.reload,
  };

  const extras = (extraSegments ?? []).filter((s) => !s.coordinatorOnly || me.is_coordinator);
  const segmentOptions = [
    { value: SEGMENT_QUESTIONS, label: `Вопросы${questions.data ? ` (${questionItems.length})` : ''}` },
    {
      value: SEGMENT_CLARIFICATIONS,
      label: `Уточнения по ТЗ${clarifications.data ? ` (${clarificationItems.length})` : ''}`,
    },
    ...extras.map((s) => ({ value: s.key, label: s.label })),
  ];
  const activeExtra = extras.find((s) => s.key === segment);
  const reloadAll = async () => {
    await Promise.all([questions.reload(), clarifications.reload()]);
  };

  return (
    <div className={styles.root} style={cssVars}>
      {!access.anchor.has_calc_tender ? (
        <Alert
          type="info"
          showIcon
          className={styles.rootAlert}
          message="Расчёт тендера не загружен — вопросы и уточнения доступны, выбор позиции Заказчика недоступен"
        />
      ) : null}

      <div className={styles.toolbar}>
        <div ref={segmentsRef} className={styles.segments}>
          <Segmented value={segment} onChange={(v) => setSegment(String(v))} options={segmentOptions} />
        </div>
        <div className={styles.toolbarActions}>
          {segment === SEGMENT_CLARIFICATIONS ? (
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setClarTarget({ open: true, item: null })}>
              Добавить уточнение
            </Button>
          ) : (
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>
              Добавить вопрос
            </Button>
          )}
          {me.is_coordinator ? renderToolbarActions?.(ctx) : null}
        </div>
      </div>

      {segment === SEGMENT_QUESTIONS ? (
        questions.loading && !questions.data ? (
          <div className={styles.center}>
            <Spin />
          </div>
        ) : (
          <QuestionsView
            items={questionItems}
            loading={questions.loading}
            error={questions.error}
            onOpen={setOpenQuestionId}
          />
        )
      ) : null}

      {segment === SEGMENT_CLARIFICATIONS ? (
        <ClarificationsView
          items={clarificationItems}
          loading={clarifications.loading}
          error={clarifications.error}
          onOpen={(item) => setClarTarget({ open: true, item })}
        />
      ) : null}

      {activeExtra ? activeExtra.render(ctx) : null}

      <QuestionDrawer
        open={openQuestionId !== null}
        tenderNumber={tenderNumber}
        questionId={openQuestionId}
        me={me}
        users={userItems}
        questions={questionItems}
        onClose={() => setOpenQuestionId(null)}
        onChanged={() => void questions.reload()}
      />

      <QuestionCreateDrawer
        open={createOpen}
        tenderNumber={tenderNumber}
        users={userItems}
        questions={questionItems}
        allowDirection
        onCreate={({ fields, submit, direction }) =>
          createQaQuestion(tenderNumber, { ...fields, text: fields.text ?? '', submit, direction })
        }
        onCreated={() => {
          setCreateOpen(false);
          message.success('Вопрос сохранён');
          void questions.reload();
        }}
        onClose={() => setCreateOpen(false)}
      />

      <ClarificationDrawer
        open={clarTarget.open}
        tenderNumber={tenderNumber}
        clarification={clarTarget.item}
        me={me}
        users={userItems}
        questions={questionItems}
        sections={sectionNames}
        onClose={() => setClarTarget((t) => ({ ...t, open: false }))}
        onChanged={() => void reloadAll()}
      />
    </div>
  );
};
