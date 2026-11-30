import { FC, ReactNode, useEffect, useState } from 'react';
import { Button, Tooltip } from 'antd';
import { DownloadOutlined, UploadOutlined } from '@ant-design/icons';
import { fetchQaPackageCandidates } from '../../../../lib/api/tenderQaPackages';
import { ImportDrawer } from './ImportDrawer';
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
}) => {
  const { tenderNumber, questions } = ctx;
  const [candidatesCount, setCandidatesCount] = useState<number | null>(null);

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

  return (
    <>
      <Tooltip title={candidatesCount === 0 ? NO_CANDIDATES_TEXT : undefined}>
        <Button icon={<DownloadOutlined />} onClick={() => onWizardOpenChange(true)}>
          Скачать форму для заказчика
        </Button>
      </Tooltip>
      <Button icon={<UploadOutlined />} onClick={() => onImportOpenChange(true)}>
        Загрузить ответы
      </Button>
      {legacyAction}

      <PackageWizard
        open={wizardOpen}
        ctx={ctx}
        onClose={() => onWizardOpenChange(false)}
        onCreated={() => {
          void ctx.reloadQuestions();
          onChanged();
        }}
      />
      <ImportDrawer
        open={importOpen}
        ctx={ctx}
        sourceId={importSourceId}
        onClose={() => onImportOpenChange(false)}
        onChanged={onChanged}
      />
    </>
  );
};
