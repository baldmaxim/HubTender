import React, { useMemo, useState } from 'react';
import { Button, Drawer } from 'antd';
import { FileTextOutlined, QuestionCircleOutlined } from '@ant-design/icons';
import type { Tender } from '../../../lib/types';
import { useIsMobile } from '../../../hooks/useIsMobile';
import { renderLegacyImportAction } from '../../Tenders/components/qa/renderLegacyImportAction';
import { TenderQaWithTools } from '../../Tenders/components/qa/TenderQaWithTools';
import type { IQaTenderMeta, TQaInitialSegment } from '../../Tenders/components/qa/qaSectionTypes';

interface PositionQaButtonsProps {
  tender: Tender;
}

const linkStyle: React.CSSProperties = { fontSize: 12 };

/** Кнопки «Уточнение ТЗ» и «Вопросы» шапки: открывают раздел «Вопросы и уточнения» в Drawer. */
export const PositionQaButtons: React.FC<PositionQaButtonsProps> = ({ tender }) => {
  const { isPhone } = useIsMobile();
  const [open, setOpen] = useState(false);
  const [mounted, setMounted] = useState(false);
  const [segment, setSegment] = useState<TQaInitialSegment>('questions');

  const meta = useMemo<IQaTenderMeta>(
    () => ({ title: tender.title, clientName: tender.client_name, calcTenderId: tender.id }),
    [tender.title, tender.client_name, tender.id],
  );

  if (!tender.tender_number) return null;

  const show = (next: TQaInitialSegment) => {
    setSegment(next);
    setMounted(true);
    setOpen(true);
  };

  return (
    <>
      <Button icon={<FileTextOutlined />} size="small" onClick={() => show('clarifications')}>
        Уточнение ТЗ
      </Button>
      <Button icon={<QuestionCircleOutlined />} size="small" onClick={() => show('questions')}>
        Вопросы
      </Button>
      {mounted ? (
        <Drawer
          open={open}
          onClose={() => setOpen(false)}
          width={isPhone ? '100%' : 1100}
          destroyOnHidden
          title={`Вопросы и уточнения — ${tender.tender_number} ${tender.title}`}
          extra={
            <div style={{ display: 'flex', flexDirection: 'column', gap: 2, alignItems: 'flex-end' }}>
              {tender.qa_form_link ? (
                <a href={tender.qa_form_link} target="_blank" rel="noopener noreferrer" style={linkStyle}>
                  Исходная таблица вопросов (Google)
                </a>
              ) : null}
              {tender.tz_link ? (
                <a href={tender.tz_link} target="_blank" rel="noopener noreferrer" style={linkStyle}>
                  Исходная таблица уточнений (Google)
                </a>
              ) : null}
            </div>
          }
        >
          <TenderQaWithTools
            key={`${tender.tender_number}:${segment}`}
            tenderNumber={tender.tender_number}
            tenderMeta={meta}
            initialSegment={segment}
            renderLegacyAction={renderLegacyImportAction}
          />
        </Drawer>
      ) : null}
    </>
  );
};
