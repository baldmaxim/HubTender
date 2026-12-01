import { FC, ReactNode, Ref } from 'react';
import { Badge, Button, Input, Segmented } from 'antd';
import { CloseOutlined, FilterOutlined, PlusOutlined, SearchOutlined } from '@ant-design/icons';
import {
  CHIP_LABEL,
  CHIP_ORDER,
  type IQuestionFilters,
  type QuestionChip,
} from './questionFilters';
import styles from './qaQuestions.module.css';

interface IQuestionFiltersBarProps {
  value: IQuestionFilters;
  onChange: (next: IQuestionFilters) => void;
  counts: Record<QuestionChip, number>;
  /** Активны ли фильтры окна «Фильтры» (кнопка-акцент и чип «Сбросить фильтры»). */
  extraActive: boolean;
  /** Число активных фильтров (раздел, ответственный, пакет, вид) — на кнопке «Фильтры». */
  extraCount: number;
  onOpenFilters: () => void;
  onResetExtra: () => void;
  onAdd: () => void;
  addRef: Ref<HTMLButtonElement>;
  isMobile: boolean;
  /** Правая часть: «Скачать форму» и «⋯». */
  tools: ReactNode;
}

/** Тулбар списка вопросов: «+ Вопрос», поиск, чипы статусов, чип сброса фильтров, инструменты. */
export const QuestionFiltersBar: FC<IQuestionFiltersBarProps> = ({
  value,
  onChange,
  counts,
  extraActive,
  extraCount,
  onOpenFilters,
  onResetExtra,
  onAdd,
  addRef,
  isMobile,
  tools,
}) => {
  const chipsRow = (
    <div className={styles.chipsRow}>
      <div className={styles.chipsWrap}>{renderChips(value, onChange, counts)}</div>
      <Badge count={extraCount} size="small" offset={[-4, 4]}>
        <Button
          type={extraActive ? 'primary' : 'default'}
          icon={<FilterOutlined />}
          className={styles.filtersBtn}
          aria-label="Фильтры"
          onClick={onOpenFilters}
        >
          <span className={styles.filtersBtnText}>Фильтры</span>
        </Button>
      </Badge>
    </div>
  );

  return (
    <div className={styles.toolbar}>
      <div className={styles.toolbarMain}>
        {isMobile ? null : (
          <Button ref={addRef} type="primary" icon={<PlusOutlined />} className={styles.addBtn} onClick={onAdd}>
            Вопрос
          </Button>
        )}
        <Input
          className={styles.search}
          prefix={<SearchOutlined aria-hidden />}
          value={value.query}
          onChange={(e) => onChange({ ...value, query: e.target.value })}
          allowClear
          placeholder="Поиск по вопросу, ответу, решению"
          aria-label="Поиск по вопросам"
        />
        {isMobile ? null : chipsRow}
        <div className={styles.tools}>{tools}</div>
      </div>
      {isMobile ? chipsRow : null}
      {extraActive ? (
        <Button size="small" className={styles.resetChip} icon={<CloseOutlined />} iconPosition="end" onClick={onResetExtra}>
          Сбросить фильтры
        </Button>
      ) : null}
      {isMobile ? (
        <Button
          ref={addRef}
          type="primary"
          shape="circle"
          icon={<PlusOutlined />}
          className={styles.fab}
          aria-label="Добавить вопрос"
          onClick={onAdd}
        />
      ) : null}
    </div>
  );
};

const renderChips = (
  value: IQuestionFilters,
  onChange: (next: IQuestionFilters) => void,
  counts: Record<QuestionChip, number>,
) => (
  <Segmented<QuestionChip>
    value={value.chip}
    onChange={(chip) => onChange({ ...value, chip })}
    options={CHIP_ORDER.map((chip) => ({ value: chip, label: `${CHIP_LABEL[chip]} ${counts[chip]}` }))}
    aria-label="Фильтр по статусу"
  />
);
