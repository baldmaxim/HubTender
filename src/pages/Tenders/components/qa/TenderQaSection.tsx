import { FC, useMemo, useState } from 'react';
import { Alert, Button, Result, Segmented, Spin } from 'antd';
import type { IQaAnchor } from '../../../../lib/api/tenderQa.types';
import { ClarificationPanel } from './ClarificationPanel';
import { ClarificationQuickAdd } from './ClarificationQuickAdd';
import { ClarificationsView } from './ClarificationsView';
import { useElementWidth } from './hooks/useElementWidth';
import { useQaCssVars } from './hooks/useQaCssVars';
import { useTenderQaAnchor } from './hooks/useTenderQaAnchor';
import { useTenderQaClarifications } from './hooks/useTenderQaClarifications';
import { useTenderQaQuestions } from './hooks/useTenderQaQuestions';
import { useTenderQaUsers } from './hooks/useTenderQaUsers';
import { QaMasterDetail } from './QaMasterDetail';
import { QuestionPanel } from './QuestionPanel';
import { QuestionQuickAdd } from './QuestionQuickAdd';
import { QuestionsView } from './QuestionsView';
import type { IQaSectionContext, ITenderQaSectionProps, TQaSegment } from './qaSectionTypes';
import { QA_NO_ACCESS_TEXT, SECTION_SUGGESTIONS } from './statusMeta';
import styles from './qa.module.css';
import pageStyles from './qaPage.module.css';

/** Ширина раздела (px), с которой список и карточка стоят рядом (≈ экран 1200 px при свёрнутом меню). */
const SPLIT_MIN_WIDTH = 1040;

/**
 * Корень раздела «Вопросы и уточнения» — страница /tender-qa. Занимает всю высоту родителя;
 * список и карточка прокручиваются независимо (QaMasterDetail), никаких Drawer.
 */
export const TenderQaSection: FC<ITenderQaSectionProps> = ({
  registryId,
  tenderNumber: tenderNumberProp,
  tenderMeta,
  segment,
  onSegmentChange,
  renderToolbarActions,
  extraSegments,
}) => {
  const cssVars = useQaCssVars();
  const [rootRef, rootWidth] = useElementWidth();
  const split = rootWidth >= SPLIT_MIN_WIDTH;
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

  const [openQuestionId, setOpenQuestionId] = useState<string | null>(null);
  const [openClarificationId, setOpenClarificationId] = useState<string | null>(null);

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
    { value: 'questions', label: `Вопросы${questions.data ? ` (${questionItems.length})` : ''}` },
    {
      value: 'clarifications',
      label: `Уточнения по ТЗ${clarifications.data ? ` (${clarificationItems.length})` : ''}`,
    },
    ...extras.map((s) => ({ value: s.key, label: s.label })),
  ];
  const activeExtra = extras.find((s) => s.key === segment);
  const activeSegment = segment === 'clarifications' || activeExtra ? segment : 'questions';
  const openClarification = clarificationItems.find((c) => c.id === openClarificationId) ?? null;
  // Узкий экран, карточка вместо списка: шапку раздела прячем — карточке нужна вся высота.
  const cardOpen =
    !split &&
    ((activeSegment === 'questions' && openQuestionId !== null) ||
      (activeSegment === 'clarifications' && openClarification !== null));
  const hiddenWhenCard = cardOpen ? pageStyles.paneHidden : '';
  const reloadAll = async () => {
    await Promise.all([questions.reload(), clarifications.reload()]);
  };

  return (
    <div ref={rootRef} className={styles.root} style={cssVars}>
      {!access.anchor.has_calc_tender ? (
        <Alert
          type="info"
          showIcon
          className={`${styles.rootAlert} ${hiddenWhenCard}`}
          message="Расчёт тендера не загружен — вопросы и уточнения доступны, выбор позиции Заказчика недоступен"
        />
      ) : null}

      <div className={`${styles.toolbar} ${hiddenWhenCard}`}>
        <div className={styles.segments}>
          <Segmented
            value={activeSegment}
            onChange={(v) => onSegmentChange(String(v) as TQaSegment)}
            options={segmentOptions}
          />
        </div>
        {me.is_coordinator && renderToolbarActions ? (
          <div className={styles.toolbarActions}>{renderToolbarActions(ctx)}</div>
        ) : null}
      </div>

      <div className={pageStyles.body}>
        {activeSegment === 'questions' ? (
          questions.loading && !questions.data ? (
            <div className={styles.center}>
              <Spin />
            </div>
          ) : (
            <QaMasterDetail
              split={split}
              hasDetail={openQuestionId !== null}
              placeholder="Выберите вопрос в списке"
              list={
                <QuestionsView
                  items={questionItems}
                  loading={questions.loading}
                  error={questions.error}
                  onOpen={setOpenQuestionId}
                  selectedId={openQuestionId}
                  compact={split}
                  addRow={
                    <QuestionQuickAdd
                      tenderNumber={tenderNumber}
                      users={userItems}
                      sections={sectionNames}
                      onCreated={() => void questions.reload()}
                    />
                  }
                />
              }
              detail={
                openQuestionId ? (
                  <QuestionPanel
                    key={openQuestionId}
                    tenderNumber={tenderNumber}
                    questionId={openQuestionId}
                    me={me}
                    users={userItems}
                    questions={questionItems}
                    onBack={split ? null : () => setOpenQuestionId(null)}
                    onChanged={() => void questions.reload()}
                  />
                ) : null
              }
            />
          )
        ) : null}

        {activeSegment === 'clarifications' ? (
          <QaMasterDetail
            split={split}
            hasDetail={openClarification !== null}
            placeholder="Выберите уточнение в списке"
            list={
              <ClarificationsView
                items={clarificationItems}
                loading={clarifications.loading}
                error={clarifications.error}
                onOpen={(item) => setOpenClarificationId(item.id)}
                selectedId={openClarificationId}
                addRow={
                  <ClarificationQuickAdd
                    tenderNumber={tenderNumber}
                    sections={sectionNames}
                    onCreated={() => void clarifications.reload()}
                  />
                }
              />
            }
            detail={
              openClarification ? (
                <ClarificationPanel
                  key={openClarification.id}
                  tenderNumber={tenderNumber}
                  clarification={openClarification}
                  me={me}
                  users={userItems}
                  questions={questionItems}
                  sections={sectionNames}
                  onBack={split ? null : () => setOpenClarificationId(null)}
                  onDeleted={() => setOpenClarificationId(null)}
                  onChanged={() => void reloadAll()}
                />
              ) : null
            }
          />
        ) : null}

        {activeExtra ? <div className={pageStyles.extraPane}>{activeExtra.render(ctx)}</div> : null}
      </div>
    </div>
  );
};
