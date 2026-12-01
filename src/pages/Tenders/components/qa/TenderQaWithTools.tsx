import { FC, ReactNode, useCallback, useMemo, useState } from 'react';
import type { MenuProps } from 'antd';
import { ImportsView } from './ImportsView';
import { PackagesView } from './PackagesView';
import { QaToolbarActions } from './QaToolbarActions';
import type { IQaExtraSegment, IQaSectionContext, IQaTenderSourceProps, TQaSegment } from './qaSectionTypes';
import { TenderQaSection } from './TenderQaSection';

interface ITenderQaWithToolsProps extends IQaTenderSourceProps {
  segment: TQaSegment;
  onSegmentChange: (segment: TQaSegment) => void;
  /**
   * ТОЧКА РАСШИРЕНИЯ «Перенос из таблицы»: следующий шаг передаёт сюда кнопку и её модалку
   * (рендерится в тулбаре координатора после «Загрузить ответы»; ctx.reloadQuestions и
   * ctx.reloadClarifications — для обновления списков после записи).
   */
  renderLegacyAction?: (ctx: IQaSectionContext) => ReactNode;
}

/**
 * «Вопросы и уточнения» с инструментами координатора: пакеты для заказчика и загрузка ответов.
 * Хранит общее состояние (мастер, импорт, счётчик обновления списков) и собирает слоты TenderQaSection.
 */
export const TenderQaWithTools: FC<ITenderQaWithToolsProps> = ({
  registryId,
  tenderNumber,
  tenderMeta,
  segment,
  onSegmentChange,
  renderLegacyAction,
}) => {
  const [refreshKey, setRefreshKey] = useState(0);
  const [wizardOpen, setWizardOpen] = useState(false);
  const [importState, setImportState] = useState<{ open: boolean; sourceId: string | null }>({
    open: false,
    sourceId: null,
  });

  const bump = useCallback(() => setRefreshKey((k) => k + 1), []);

  const renderToolbarActions = useCallback(
    (ctx: IQaSectionContext) => (
      <QaToolbarActions
        ctx={ctx}
        wizardOpen={wizardOpen}
        onWizardOpenChange={setWizardOpen}
        importOpen={importState.open}
        importSourceId={importState.sourceId}
        onImportOpenChange={(open) => setImportState((prev) => ({ open, sourceId: open ? prev.sourceId : null }))}
        onChanged={bump}
        legacyAction={renderLegacyAction?.(ctx)}
      />
    ),
    [wizardOpen, importState, bump, renderLegacyAction],
  );

  const renderQuestionsTools = useCallback(
    (ctx: IQaSectionContext, extraMenuItems: MenuProps['items'], isMobile: boolean) => (
      <QaToolbarActions
        ctx={ctx}
        variant="menu"
        extraMenuItems={extraMenuItems}
        isMobile={isMobile}
        wizardOpen={wizardOpen}
        onWizardOpenChange={setWizardOpen}
        importOpen={importState.open}
        importSourceId={importState.sourceId}
        onImportOpenChange={(open) => setImportState((prev) => ({ open, sourceId: open ? prev.sourceId : null }))}
        onChanged={bump}
        legacyAction={renderLegacyAction?.(ctx)}
      />
    ),
    [wizardOpen, importState, bump, renderLegacyAction],
  );

  const extraSegments = useMemo<IQaExtraSegment[]>(
    () => [
      {
        key: 'packages',
        label: 'Пакеты',
        coordinatorOnly: true,
        render: (ctx) => <PackagesView ctx={ctx} refreshKey={refreshKey} onChanged={bump} />,
      },
      {
        key: 'imports',
        label: 'Загрузки',
        coordinatorOnly: true,
        render: (ctx) => (
          <ImportsView
            ctx={ctx}
            refreshKey={refreshKey}
            onOpen={(sourceId) => setImportState({ open: true, sourceId })}
          />
        ),
      },
    ],
    [refreshKey, bump],
  );

  return (
    <TenderQaSection
      registryId={registryId}
      tenderNumber={tenderNumber}
      tenderMeta={tenderMeta}
      segment={segment}
      onSegmentChange={onSegmentChange}
      renderToolbarActions={renderToolbarActions}
      renderQuestionsTools={renderQuestionsTools}
      extraSegments={extraSegments}
    />
  );
};
