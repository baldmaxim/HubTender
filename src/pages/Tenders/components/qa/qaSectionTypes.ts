import type { ReactNode } from 'react';
import type { IQaAnchor, IQaMe, IQaQuestionItem } from '../../../../lib/api/tenderQa.types';

/** Контекст раздела для слотов тулбара и дополнительных сегментов (пакеты, загрузки, перенос). */
export interface IQaSectionContext {
  tenderNumber: string;
  anchor: IQaAnchor;
  me: IQaMe;
  isCoordinator: boolean;
  questions: IQaQuestionItem[];
  /** Перечитать вопросы (после загрузки ответов, формирования пакета, переноса). */
  reloadQuestions: () => Promise<void>;
  /** Перечитать уточнения (после переноса из таблицы). */
  reloadClarifications: () => Promise<void>;
}

/** Дополнительный сегмент (например, «Пакеты» или «Загрузки»); добавляется следующим шагом. */
export interface IQaExtraSegment {
  key: string;
  label: string;
  coordinatorOnly?: boolean;
  render: (ctx: IQaSectionContext) => ReactNode;
}

export interface ITenderQaSectionProps {
  /** id строки «Перечня тендеров» — по нему сервер определяет номер тендера. */
  registryId: string;
  /** Кнопки тулбара для координатора: «Скачать форму для заказчика», «Загрузить ответы», «Перенос из таблицы». */
  renderToolbarActions?: (ctx: IQaSectionContext) => ReactNode;
  /** Сегменты после «Вопросы» и «Уточнения по ТЗ»: «Пакеты», «Загрузки». */
  extraSegments?: IQaExtraSegment[];
}
