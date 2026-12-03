import React, { useState } from 'react';
import { Button, Modal } from 'antd';
import { PaperClipOutlined } from '@ant-design/icons';
import { TenderKpTab } from '../../Tenders/components/kp/TenderKpTab';

interface PositionKpButtonProps {
  tenderNumber: string | null | undefined;
}

/** Кнопка «КП» шапки: открывает окно с файлами КП тендера из портала. */
export const PositionKpButton: React.FC<PositionKpButtonProps> = ({ tenderNumber }) => {
  const [open, setOpen] = useState(false);
  const number = tenderNumber?.trim() || null;

  if (!number) return null;

  return (
    <>
      <Button icon={<PaperClipOutlined />} size="small" onClick={() => setOpen(true)}>
        КП
      </Button>
      <Modal
        open={open}
        title={`КП — тендер ${number}`}
        footer={null}
        destroyOnHidden
        width="min(960px, calc(100vw - 16px))"
        onCancel={() => setOpen(false)}
      >
        <TenderKpTab tenderNumber={number} />
      </Modal>
    </>
  );
};
