import { FC, ReactNode, useState } from 'react';
import { Button } from 'antd';
import type { MenuProps } from 'antd';
import { DownloadOutlined, FileExcelOutlined, UploadOutlined } from '@ant-design/icons';
import { useQaFormDownload } from './hooks/useQaFormDownload';
import { ImportModal } from './ImportModal';
import { LegacyImportModal } from './LegacyImportModal';
import { QaMoreMenu } from './QaMoreMenu';
import type { IQaSectionContext } from './qaSectionTypes';

interface IQaToolbarActionsProps {
  ctx: IQaSectionContext;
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

/** Кнопки тулбара координатора и их панели: скачивание формы, загрузка ответов, перенос из таблицы. */
export const QaToolbarActions: FC<IQaToolbarActionsProps> = ({
  ctx,
  importOpen,
  importSourceId,
  onImportOpenChange,
  onChanged,
  legacyAction,
  variant = 'inline',
  extraMenuItems = [],
  isMobile = false,
}) => {
  const { tenderNumber } = ctx;
  const [legacyOpen, setLegacyOpen] = useState(false);
  const form = useQaFormDownload(tenderNumber);

  const menu = variant === 'menu';
  const downloadButton = (
    <Button icon={<DownloadOutlined />} loading={form.loading} onClick={() => void form.download()}>
      Скачать форму для заказчика
    </Button>
  );

  const menuItems: MenuProps['items'] = [
    ...(isMobile
      ? [
          {
            key: 'download',
            icon: <DownloadOutlined />,
            label: 'Скачать форму для заказчика',
            onClick: () => void form.download(),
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
