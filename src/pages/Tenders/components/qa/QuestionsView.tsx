import { FC, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { App, Button } from 'antd';
import type { MenuProps } from 'antd';
import { ColumnWidthOutlined, DownloadOutlined, FilterOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import { runQaQuestionAction, updateQaDecision } from '../../../../lib/api/tenderQa';
import type { IQaMe, IQaErrorInfo, IQaQuestionItem, IQaUser, QaQuestionAction } from '../../../../lib/api/tenderQa.types';
import { useQaFormDownload } from './hooks/useQaFormDownload';
import { useQuestionColumns } from './hooks/useQuestionColumns';
import { useQuestionDraft } from './hooks/useQuestionDraft';
import { useQuestionMutate } from './hooks/useQuestionMutate';
import { useUnsavedGuard } from './hooks/useUnsavedGuard';
import { QaMoreMenu } from './QaMoreMenu';
import { DRAFT_ROW, type TQuestionRow } from './questionRows';
import { QuestionActions } from './QuestionActions';
import { QuestionCards } from './QuestionCards';
import { QuestionColumnsModal } from './QuestionColumnsModal';
import { QuestionDetailsDrawer, type IDetailsTarget } from './QuestionDetailsDrawer';
import { QuestionDraftRow } from './QuestionDraftRow';
import { QuestionExpanded } from './QuestionExpanded';
import { QuestionFiltersBar } from './QuestionFiltersBar';
import { QuestionFiltersModal } from './QuestionFiltersModal';
import { QuestionsTable } from './QuestionsTable';
import {
  EMPTY_QUESTION_FILTERS,
  buildFilterOptions,
  countChips,
  filterQuestions,
  hasExtraFilters,
  type IQuestionFilters,
} from './questionFilters';
import { getQuestionPermissions } from './questionRules';
import styles from './qaQuestions.module.css';
import pageStyles from './qaPage.module.css';

interface IQuestionsViewProps {
  tenderNumber: string;
  me: IQaMe;
  users: IQaUser[];
  /** Разделы для подсказок в строке добавления. */
  sections: string[];
  items: IQaQuestionItem[];
  loading: boolean;
  error: IQaErrorInfo | null;
  /** Перечитать список вопросов. */
  onReload: () => Promise<void>;
  /** Правая часть тулбара (для координатора: «Скачать форму» и «⋯» с его пунктами); иначе — форма и «⋯». */
  renderTools?: (extraMenuItems: MenuProps['items'], isMobile: boolean) => ReactNode;
}

const HIGHLIGHT_MS = 1500;

/**
 * Список вопросов на всю ширину: тулбар, таблица (≥ 768 px) или карточки (< 768 px).
 * Вопрос раскрывается в строке; редкое — в Drawer «Подробнее»; добавление — первой строкой.
 */
export const QuestionsView: FC<IQuestionsViewProps> = ({
  tenderNumber,
  me,
  users,
  sections,
  items,
  loading,
  error,
  onReload,
  renderTools,
}) => {
  const { message } = App.useApp();
  const { isMobile } = useIsMobile();
  const guard = useUnsavedGuard();
  const form = useQaFormDownload(tenderNumber);
  const scrollRef = useRef<HTMLDivElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const [filters, setFilters] = useState<IQuestionFilters>(EMPTY_QUESTION_FILTERS);
  const [page, setPage] = useState(1);
  const [expandedIds, setExpandedIds] = useState<string[]>([]);
  const [adding, setAdding] = useState(false);
  const [highlightId, setHighlightId] = useState<string | null>(null);
  const [details, setDetails] = useState<IDetailsTarget | null>(null);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [columnsOpen, setColumnsOpen] = useState(false);
  const [optional, setOptional] = useQuestionColumns();
  const highlightTimer = useRef<number | null>(null);

  const defaultResponsible = users.some((u) => u.id === me.user_id) ? me.user_id : null;
  const draft = useQuestionDraft(defaultResponsible);

  const options = useMemo(() => buildFilterOptions(items), [items]);
  const counts = useMemo(() => countChips(items, filters), [items, filters]);
  // Новые вопросы сверху (по номеру); сортировку колонками не даём.
  const sorted = useMemo(
    () => [...filterQuestions(items, filters)].sort((a, b) => b.seq - a.seq),
    [items, filters],
  );
  const rows = useMemo<TQuestionRow[]>(() => (adding ? [DRAFT_ROW, ...sorted] : sorted), [adding, sorted]);

  useEffect(
    () => () => {
      if (highlightTimer.current !== null) window.clearTimeout(highlightTimer.current);
    },
    [],
  );

  const changeFilters = (next: IQuestionFilters) => {
    setFilters(next);
    setPage(1);
  };

  const toggle = useCallback(
    (id: string) =>
      guard(() => setExpandedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))),
    [guard],
  );

  const refresh = useCallback(async () => {
    await onReload();
  }, [onReload]);
  const mutate = useQuestionMutate(refresh);

  const handleAction = async (q: IQaQuestionItem, action: QaQuestionAction, reason?: string) => {
    await mutate(async () => {
      let version = q.row_version;
      // Закрытие без решения: сервер требует решение или «принято к сведению» — ставим отметку сами.
      if (action === 'close' && !(q.decision_text ?? '').trim() && !q.acknowledged) {
        version = (await updateQaDecision(tenderNumber, q.id, version, { acknowledged: true })).row_version;
      }
      await runQaQuestionAction(tenderNumber, q.id, version, action, reason);
    });
  };

  const handleAdd = () => {
    setAdding(true);
    setPage(1);
    scrollRef.current?.scrollTo({ top: 0 });
  };

  const handleCloseAdd = () => {
    setAdding(false);
    addRef.current?.focus();
  };

  const handleCreated = async (created: IQaQuestionItem, failedFiles: number) => {
    // Чип/поиск не должны спрятать только что созданный вопрос.
    if (filterQuestions([created], filters).length === 0) setFilters(EMPTY_QUESTION_FILTERS);
    setPage(1);
    setHighlightId(created.id);
    if (highlightTimer.current !== null) window.clearTimeout(highlightTimer.current);
    highlightTimer.current = window.setTimeout(() => setHighlightId(null), HIGHLIGHT_MS);
    if (failedFiles > 0) {
      message.warning(
        `Вопрос В-${created.seq} создан, не загружено файлов: ${failedFiles}. Добавьте их в раскрытой строке`,
      );
      setExpandedIds((prev) => (prev.includes(created.id) ? prev : [...prev, created.id]));
    }
    await onReload();
  };

  const draftNode = (
    <QuestionDraftRow
      tenderNumber={tenderNumber}
      users={users}
      sections={sections}
      draft={draft}
      onCreated={(created, failed) => void handleCreated(created, failed)}
      onClose={handleCloseAdd}
    />
  );

  const renderMenu = (q: IQaQuestionItem) => (
    <QuestionActions
      question={q}
      perms={getQuestionPermissions(q, me)}
      onAction={(action, reason) => handleAction(q, action, reason)}
      onDetails={(mode) => guard(() => setDetails({ id: q.id, mode }))}
    />
  );

  const renderExpanded = (q: IQaQuestionItem) => (
    <QuestionExpanded tenderNumber={tenderNumber} question={q} me={me} onChanged={() => void onReload()} />
  );

  const extraMenuItems: MenuProps['items'] = [
    { key: 'columns', icon: <ColumnWidthOutlined />, label: 'Настройка колонок', onClick: () => setColumnsOpen(true) },
    { key: 'filters', icon: <FilterOutlined />, label: 'Фильтры…', onClick: () => setFiltersOpen(true) },
  ];
  // Без renderTools (не координатор): «Скачать форму для заказчика» доступна всем участникам.
  const defaultTools = isMobile ? (
    <QaMoreMenu
      items={[
        { key: 'form', icon: <DownloadOutlined />, label: 'Скачать форму для заказчика', onClick: () => void form.download() },
        ...extraMenuItems,
      ]}
    />
  ) : (
    <>
      <Button icon={<DownloadOutlined />} loading={form.loading} onClick={() => void form.download()}>
        Скачать форму для заказчика
      </Button>
      <QaMoreMenu items={extraMenuItems} />
    </>
  );
  const tools = renderTools ? renderTools(extraMenuItems, isMobile) : defaultTools;

  return (
    <div className={pageStyles.questionsView}>
      <QuestionFiltersBar
        value={filters}
        onChange={changeFilters}
        counts={counts}
        extraActive={hasExtraFilters(filters)}
        onResetExtra={() =>
          changeFilters({ ...EMPTY_QUESTION_FILTERS, query: filters.query, chip: filters.chip })
        }
        onAdd={handleAdd}
        addRef={addRef}
        isMobile={isMobile}
        tools={tools}
      />
      {error ? <div className={styles.errorText}>Не удалось загрузить список: {error.message}</div> : null}
      {isMobile ? (
        <QuestionCards
          items={sorted}
          expandedIds={expandedIds}
          onToggle={toggle}
          highlightId={highlightId}
          draft={adding ? draftNode : null}
          renderMenu={renderMenu}
          renderExpanded={renderExpanded}
        />
      ) : (
        <QuestionsTable
          rows={rows}
          loading={loading}
          optional={optional}
          expandedIds={expandedIds}
          onToggle={toggle}
          highlightId={highlightId}
          page={page}
          onPageChange={setPage}
          scrollRef={scrollRef}
          renderDraft={() => draftNode}
          renderMenu={renderMenu}
          renderExpanded={renderExpanded}
        />
      )}
      <QuestionDetailsDrawer
        tenderNumber={tenderNumber}
        target={details}
        questions={items}
        me={me}
        users={users}
        onClose={() => setDetails(null)}
        onChanged={() => void onReload()}
      />
      <QuestionFiltersModal
        open={filtersOpen}
        onClose={() => setFiltersOpen(false)}
        value={filters}
        onChange={changeFilters}
        sections={options.sections}
        responsibles={options.responsibles}
        packages={options.packages}
      />
      <QuestionColumnsModal open={columnsOpen} onClose={() => setColumnsOpen(false)} value={optional} onChange={setOptional} />
    </div>
  );
};

