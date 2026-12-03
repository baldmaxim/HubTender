import React from 'react';
import { Tag, Tooltip } from 'antd';
import {
  CopyOutlined,
  CheckOutlined,
  DeleteOutlined,
  MoreOutlined,
  ClearOutlined,
  FileTextOutlined,
  FileAddOutlined,
  PlusOutlined,
  VerticalAlignBottomOutlined,
} from '@ant-design/icons';
import type { ClientPosition } from '../../../lib/types';

interface PositionRowActionsProps {
  record: ClientPosition;
  isLeaf: boolean;
  isExpanded: boolean;
  currentTheme: string;
  readOnly?: boolean;
  copiedPositionId: string | null;
  copiedNotePositionId: string | null;
  selectedTargetIds: Set<string>;
  isDeleteSelectionMode: boolean;
  selectedDeleteIds: Set<string>;
  isLevelChangeMode: boolean;
  selectedLevelChangeIds: Set<string>;
  isPositionDeleteMode: boolean;
  selectedPositionDeleteIds: Set<string>;
  canChangeLevel: boolean;
  canDeletePositions: boolean;
  onToggleSelection: (positionId: string, event: React.MouseEvent) => void;
  onToggleDeleteSelection?: (positionId: string, event: React.MouseEvent) => void;
  onToggleLevelChangeSelection?: (positionId: string, event: React.MouseEvent) => void;
  onTogglePositionDeleteSelection?: (positionId: string, event: React.MouseEvent) => void;
  onCopyPosition: (positionId: string, event: React.MouseEvent) => void;
  onCopyNote: (positionId: string, noteValue: string | null, event: React.MouseEvent) => void;
  onClearNote: (positionId: string, event: React.MouseEvent) => void;
  onOpenAdditionalModal: (parentId: string, event: React.MouseEvent) => void;
  onDeleteAdditionalPosition: (positionId: string, positionName: string, event: React.MouseEvent) => void;
  onStartDeleteSelection: (positionId: string, event: React.MouseEvent) => void;
  onStartLevelChange: (event: React.MouseEvent) => void;
  onStartPositionDeleteSelection?: (positionId: string, event: React.MouseEvent) => void;
  onToggleExpanded: () => void;
}

export const PositionRowActions: React.FC<PositionRowActionsProps> = ({
  record,
  isLeaf,
  isExpanded,
  currentTheme,
  readOnly,
  copiedPositionId,
  copiedNotePositionId,
  selectedTargetIds,
  isDeleteSelectionMode,
  selectedDeleteIds,
  isLevelChangeMode,
  selectedLevelChangeIds,
  isPositionDeleteMode,
  selectedPositionDeleteIds,
  canChangeLevel,
  canDeletePositions,
  onToggleSelection,
  onToggleDeleteSelection,
  onToggleLevelChangeSelection,
  onTogglePositionDeleteSelection,
  onCopyPosition,
  onCopyNote,
  onClearNote,
  onOpenAdditionalModal,
  onDeleteAdditionalPosition,
  onStartDeleteSelection,
  onStartLevelChange,
  onStartPositionDeleteSelection,
  onToggleExpanded,
}) => {
  const tooltipColor = currentTheme === 'dark' ? {
    overlayInnerStyle: { backgroundColor: '#434343', color: '#fff' }
  } : {};

  // Стиль кнопок действий с учётом readOnly (общий дедлайн истёк без extension).
  // pointerEvents: 'none' блокирует клик на уровне DOM — хуки в дополнение
  // делают defensive early-return на случай programmatic-вызовов.
  const actionStyle: React.CSSProperties = readOnly
    ? { cursor: 'not-allowed', margin: 0, opacity: 0.5, pointerEvents: 'none' }
    : { cursor: 'pointer', margin: 0 };

  return (
    <div style={{ flex: 1, display: 'flex', justifyContent: 'flex-end', alignItems: 'center', gap: 4, alignSelf: 'center' }}>
      {/* Теги выбора для вставки работ/примечания */}
      {(() => {
        const isTarget = selectedTargetIds.has(record.id);
        const targetStyle = {
          cursor: readOnly ? 'not-allowed' : 'pointer', margin: 0,
          opacity: readOnly ? 0.5 : 1, pointerEvents: readOnly ? 'none' as const : 'auto' as const,
          backgroundColor: isTarget ? '#faad14' : undefined,
          borderColor: isTarget ? '#faad14' : undefined,
          color: isTarget ? '#fff' : undefined,
        };
        const handleClick = (e: React.MouseEvent) => { e.stopPropagation(); onToggleSelection(record.id, e); };
        return (
          <>
            {isLeaf && copiedPositionId && copiedPositionId !== record.id && (
              <Tooltip title={isTarget ? 'Отменить выбор для вставки' : 'Выбрать для вставки'} {...tooltipColor}>
                <Tag color={isTarget ? 'warning' : 'success'} style={targetStyle} onClick={handleClick}>
                  <CheckOutlined />
                </Tag>
              </Tooltip>
            )}
            {copiedNotePositionId && copiedNotePositionId !== record.id && (
              <Tooltip title={isTarget ? 'Отменить выбор для вставки примечания' : 'Выбрать для вставки примечания'} {...tooltipColor}>
                <Tag color={isTarget ? 'warning' : 'lime'} style={targetStyle} onClick={handleClick}>
                  <FileAddOutlined />
                </Tag>
              </Tooltip>
            )}
          </>
        );
      })()}

      {/* Тег выбора для массового удаления работ/материалов (раздел тоже кликабелен) */}
      {isDeleteSelectionMode && (
        <Tooltip title={selectedDeleteIds.has(record.id) ? 'Отменить выбор' : 'Выбрать для удаления'} {...tooltipColor}>
          <Tag
            color={selectedDeleteIds.has(record.id) ? 'error' : 'default'}
            style={{
              cursor: 'pointer', margin: 0,
              backgroundColor: selectedDeleteIds.has(record.id) ? '#ff4d4f' : undefined,
              borderColor: selectedDeleteIds.has(record.id) ? '#ff4d4f' : undefined,
              color: selectedDeleteIds.has(record.id) ? '#fff' : undefined,
            }}
            onClick={(e) => { e.stopPropagation(); onToggleDeleteSelection?.(record.id, e); }}
          >
            <DeleteOutlined />
          </Tag>
        </Tooltip>
      )}

      {/* Тег выбора для изменения уровня иерархии */}
      {isLevelChangeMode && (
        <Tooltip title={selectedLevelChangeIds.has(record.id) ? 'Отменить выбор' : 'Выбрать для понижения уровня'} {...tooltipColor}>
          <Tag
            color={selectedLevelChangeIds.has(record.id) ? 'processing' : 'default'}
            style={{
              cursor: 'pointer', margin: 0,
              backgroundColor: selectedLevelChangeIds.has(record.id) ? '#1890ff' : undefined,
              borderColor: selectedLevelChangeIds.has(record.id) ? '#1890ff' : undefined,
              color: selectedLevelChangeIds.has(record.id) ? '#fff' : undefined,
            }}
            onClick={(e) => { e.stopPropagation(); onToggleLevelChangeSelection?.(record.id, e); }}
          >
            <VerticalAlignBottomOutlined />
          </Tag>
        </Tooltip>
      )}

      {/* Тег выбора для массового удаления строк заказчика */}
      {isPositionDeleteMode && (
        <Tooltip title={selectedPositionDeleteIds.has(record.id) ? 'Отменить выбор' : 'Выбрать для удаления'} {...tooltipColor}>
          <Tag
            color={selectedPositionDeleteIds.has(record.id) ? 'error' : 'default'}
            style={{
              cursor: 'pointer', margin: 0,
              backgroundColor: selectedPositionDeleteIds.has(record.id) ? '#ff4d4f' : undefined,
              borderColor: selectedPositionDeleteIds.has(record.id) ? '#ff4d4f' : undefined,
              color: selectedPositionDeleteIds.has(record.id) ? '#fff' : undefined,
            }}
            onClick={(e) => { e.stopPropagation(); onTogglePositionDeleteSelection?.(record.id, e); }}
          >
            <DeleteOutlined />
          </Tag>
        </Tooltip>
      )}

      {/* Раскрывающиеся кнопки действий: ряд вертикальных пар, чтобы все колонки выравнивались по двум рядам */}
      {isExpanded && (
        <div style={{ display: 'flex', gap: 4, alignItems: 'flex-start' }}>
          {/* Колонка 1: копировать работы (лист) / добавить или удалить ДОП */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
            {isLeaf && copiedPositionId !== record.id && (
              <Tooltip title="Скопировать работы и материалы" {...tooltipColor}>
                <Tag color="blue" style={actionStyle} onClick={(e) => { e.stopPropagation(); onCopyPosition(record.id, e); }}>
                  <CopyOutlined />
                </Tag>
              </Tooltip>
            )}
            {!record.is_additional ? (
              <Tooltip title="Добавить ДОП работу" {...tooltipColor}>
                <Tag color="success" style={actionStyle} onClick={(e) => { e.stopPropagation(); onOpenAdditionalModal(record.id, e); }}>
                  <PlusOutlined />
                </Tag>
              </Tooltip>
            ) : (
              <Tooltip title="Удалить ДОП работу" {...tooltipColor}>
                <Tag color="error" style={actionStyle} onClick={(e) => { e.stopPropagation(); onDeleteAdditionalPosition(record.id, record.work_name, e); }}>
                  <DeleteOutlined />
                </Tag>
              </Tooltip>
            )}
          </div>

          {/* Колонка 2: примечание ГП (лист) / очистка работ и материалов (раздел выбирает все подчинённые) */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
            {isLeaf && (
              <Tooltip title="Скопировать примечание ГП" {...tooltipColor}>
                <Tag color="purple" style={actionStyle} onClick={(e) => { e.stopPropagation(); onCopyNote(record.id, record.manual_note ?? null, e); }}>
                  <FileTextOutlined />
                </Tag>
              </Tooltip>
            )}
            <Tooltip title="Удалить работы и материалы" {...tooltipColor}>
              <Tag color="orange" style={actionStyle} onClick={(e) => { e.stopPropagation(); onStartDeleteSelection(record.id, e); }}>
                <ClearOutlined />
              </Tag>
            </Tooltip>
          </div>

          {/* Колонка 2б: очистка примечания ГП (лист и раздел, если примечание заполнено) */}
          {record.manual_note?.trim() && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
              <Tooltip title="Очистить примечание ГП" {...tooltipColor}>
                <Tag color="purple" style={actionStyle} onClick={(e) => { e.stopPropagation(); onClearNote(record.id, e); }}>
                  <DeleteOutlined />
                </Tag>
              </Tooltip>
            </div>
          )}

          {/* Колонка 3: удаление строк заказчика сверху, понижение уровня снизу */}
          {(canDeletePositions || canChangeLevel) && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
              {canDeletePositions && (
                <Tooltip title="Удалить строки заказчика" {...tooltipColor}>
                  <Tag color="red" style={actionStyle} onClick={(e) => { e.stopPropagation(); onStartPositionDeleteSelection?.(record.id, e); }}>
                    <DeleteOutlined />
                  </Tag>
                </Tooltip>
              )}
              {canChangeLevel && (
                <Tooltip title="Понизить уровень иерархии" {...tooltipColor}>
                  <Tag color="geekblue" style={actionStyle} onClick={(e) => { e.stopPropagation(); onStartLevelChange(e); }}>
                    <VerticalAlignBottomOutlined />
                  </Tag>
                </Tooltip>
              )}
            </div>
          )}
        </div>
      )}

      <Tooltip title="Действия" {...tooltipColor}>
        <Tag
          color="default"
          style={{ cursor: readOnly ? 'not-allowed' : 'pointer', margin: 0, opacity: readOnly ? 0.5 : 1, pointerEvents: readOnly ? 'none' : 'auto' }}
          onClick={(e) => { e.stopPropagation(); onToggleExpanded(); }}
        >
          <MoreOutlined />
        </Tag>
      </Tooltip>
    </div>
  );
};
