import { FC, useState } from 'react';
import { Button } from 'antd';
import { FileExcelOutlined } from '@ant-design/icons';
import { LegacyImportModal } from './LegacyImportModal';
import type { IQaSectionContext } from './qaSectionTypes';

/** Кнопка тулбара «Перенос из таблицы» + модалка; тулбар показывается только координатору. */
export const LegacyImportAction: FC<{ ctx: IQaSectionContext }> = ({ ctx }) => {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button icon={<FileExcelOutlined />} onClick={() => setOpen(true)}>
        Перенос из таблицы
      </Button>
      <LegacyImportModal open={open} ctx={ctx} onClose={() => setOpen(false)} />
    </>
  );
};
