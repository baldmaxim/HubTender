import { FC, ReactNode, useEffect, useState } from 'react';
import { Button, Tooltip } from 'antd';
import type { MenuProps } from 'antd';
import { DownloadOutlined, FileExcelOutlined, UploadOutlined } from '@ant-design/icons';
import { fetchQaPackageCandidates } from '../../../../lib/api/tenderQaPackages';
import { ImportModal } from './ImportModal';
import { LegacyImportModal } from './LegacyImportModal';
import { QaMoreMenu } from './QaMoreMenu';
import { NO_CANDIDATES_TEXT, PackageWizard } from './PackageWizard';
import type { IQaSectionContext } from './qaSectionTypes';

interface IQaToolbarActionsProps {
  ctx: IQaSectionContext;
  wizardOpen: boolean;
  onWizardOpenChange: (open: boolean) => void;
  importOpen: boolean;
  /** Источник, открытый из «Загрузок» (шаг 3); null — новая загрузка. */
  importSourceId: string | null;
  onImportOpenChange: (open: boolean) => void;
  /** Пакет или загрузка изменились — обновить списки «Пакеты» и «Загрузки». */
  onChanged: () => void;
  /** Точка расширения: кнопка «Перенос из таблицы» (следующий шаг) и её модалка. */
  legacyAction?: ReactNode;
  /**
   * inline — кнопки в строке тулбара (по умолчанию); menu — «Скачать форму» кнопкой, остальное в «⋯»
   * вместе с extraMenuItems (вкладка «Вопросы»).
   */
  variant?: 'inline' | 'menu';
  extraMenuItems?: MenuProps['items'];
  /** menu: на телефоне «Скачать форму» уходит первым пунктом «⋯». */
  isMobile?: boolean;
}

/** Кнопки тулбара координатора и их панели: мастер пакета, загрузка ответов. */
export const QaToolbarActions: FC<IQaToolbarActionsProps> = ({
  ctx,
  wizardOpen,
  onWizardOpenChange,
  importOpen,
  importSourceId,
  onImportOpenChange,
  onChanged,
  legacyAction,
  variant = 'inline',
  extraMenuItems = [],
  isMobile = false,
}) => {
  const { tenderNumber, questions } = ctx;
  const [candidatesCount, setCandidatesCount] = useState<number | null>(null);
  const [legacyOpen, setLegacyOpen] = useState(false);

  // Кандидатов считает сервер (версия вопроса и «живой» пакет): перечитываем при любом обновлении списка вопросов.
  useEffect(() => {
    let cancelled = false;
    fetchQaPackageCandidates(tenderNumber)
      .then((list) => {
        if (!cancelled) setCandidatesCount(list.length);
      })
      .catch(() => {
        if (!cancelled) setCandidatesCount(null);
      });
    return () => {
      cancelled = true;
    };
  }, [tenderNumber, questions]);

  const menu = variant === 'menu';
  const downloadButton = (
    <Tooltip title={candidatesCount === 0 ? NO_CANDIDATES_TEXT : undefined}>
      <Button icon={<DownloadOutlined />} onClick={() => onWizardOpenChange(true)}>
        Скачать форму для заказчика
      </Button>
    </Tooltip>
  );

  const menuItems: MenuProps['items'] = [
    ...(isMobile
      ? [
          {
            key: 'download',
            icon: <DownloadOutlined />,
            label: 'Скачать форму для заказчика',
            onClick: () => onWizardOpenChange(true),
          },
        ]
      : []),
    { key: 'import', icon: <UploadOutlined />, label: 'Загрузить ответы', onClick: () => onImportOpenChange(true) },
    ...(legacyAction
      ? [{ key: 'legacy', icon: <FileExcelOutlined />, label: 'Перенос из таблицы', onClick: () => setLegacyOpen(true) }]
      : []),
    { type: 'divider' as const },
    ...extraMenuItems,
  ];

  return (
    <>
      {menu ? (
        <>
          {isMobile ? null : downloadButton}
          <QaMoreMenu items={menuItems} />
          {legacyAction ? <LegacyImportModal open={legacyOpen} ctx={ctx} onClose={() => setLegacyOpen(false)} /> : null}
        </>
      ) : (
        <>
          {downloadButton}
          <Button icon={<UploadOutlined />} onClick={() => onImportOpenChange(true)}>
            Загрузить ответы
          </Button>
          {legacyAction}
        </>
      )}

      <PackageWizard
        open={wizardOpen}
        ctx={ctx}
        onClose={() => onWizardOpenChange(false)}
        onCreated={() => {
          void ctx.reloadQuestions();
          onChanged();
        }}
      />
      <ImportModal
        open={importOpen}
        ctx={ctx}
        sourceId={importSourceId}
        onClose={() => onImportOpenChange(false)}
        onChanged={onChanged}
      />
    </>
  );
};
