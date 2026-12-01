import type { ReactNode } from 'react';
import type { MenuProps } from 'antd';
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

/** Реквизиты выбранного тендера, когда раздел открыт по номеру (без запроса якоря). */
export interface IQaTenderMeta {
  title: string;
  clientName: string;
  /** id расчётного тендера (tenders.id); null — расчёт не загружен. */
  calcTenderId: string | null;
}

/** Сегменты раздела (в адресе страницы — параметр tab). «Пакеты» и «Загрузки» — только координатору. */
export type TQaSegment = 'questions' | 'clarifications' | 'packages' | 'imports';

/** Источник тендера: либо registryId (якорь с сервера), либо tenderNumber + tenderMeta. */
export interface IQaTenderSourceProps {
  /** id строки «Перечня тендеров» — по нему сервер определяет номер тендера. */
  registryId?: string;
  /** Номер тендера — альтернатива registryId; якорь не запрашивается. */
  tenderNumber?: string;
  /** Реквизиты для tenderNumber (по умолчанию — пустые). */
  tenderMeta?: IQaTenderMeta;
}

export interface ITenderQaSectionProps extends IQaTenderSourceProps {
  /** Открытый сегмент (хранится в адресе страницы). Недоступный пользователю — показываются «Вопросы». */
  segment: TQaSegment;
  onSegmentChange: (segment: TQaSegment) => void;
  /** Кнопки тулбара для координатора: «Скачать форму для заказчика», «Загрузить ответы», «Перенос из таблицы». */
  renderToolbarActions?: (ctx: IQaSectionContext) => ReactNode;
  /**
   * Правая часть тулбара вкладки «Вопросы» для координатора: «Скачать форму» и «⋯» (пункты координатора
   * + extraMenuItems самой вкладки). Если задан, renderToolbarActions на этой вкладке не показывается.
   */
  renderQuestionsTools?: (ctx: IQaSectionContext, extraMenuItems: MenuProps['items'], isMobile: boolean) => ReactNode;
  /** Сегменты после «Вопросы» и «Уточнения по ТЗ»: «Пакеты», «Загрузки». */
  extraSegments?: IQaExtraSegment[];
}
