import React from 'react';
import { Button } from 'antd';
import { FileTextOutlined, QuestionCircleOutlined } from '@ant-design/icons';
import { useNavigate } from 'react-router-dom';
import type { Tender } from '../../../lib/types';

interface PositionQaButtonsProps {
  tender: Tender;
}

/** Кнопки «Уточнение ТЗ» и «Вопросы» шапки: открывают страницу «Вопросы и уточнения» этого тендера. */
export const PositionQaButtons: React.FC<PositionQaButtonsProps> = ({ tender }) => {
  const navigate = useNavigate();

  if (!tender.tender_number) return null;

  const open = (tab: 'questions' | 'clarifications') =>
    navigate(`/tender-qa?tender=${encodeURIComponent(tender.tender_number)}&tab=${tab}`);

  return (
    <>
      <Button icon={<FileTextOutlined />} size="small" onClick={() => open('clarifications')}>
        Уточнение ТЗ
      </Button>
      <Button icon={<QuestionCircleOutlined />} size="small" onClick={() => open('questions')}>
        Вопросы
      </Button>
    </>
  );
};
