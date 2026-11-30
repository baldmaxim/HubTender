import type { ReactNode } from 'react';
import { LegacyImportAction } from './LegacyImportAction';
import type { IQaSectionContext } from './qaSectionTypes';

/** Для пропа renderLegacyAction в TenderQaWithTools (стабильная ссылка); кнопка — только координатору. */
export const renderLegacyImportAction = (ctx: IQaSectionContext): ReactNode =>
  ctx.isCoordinator ? <LegacyImportAction ctx={ctx} /> : null;
