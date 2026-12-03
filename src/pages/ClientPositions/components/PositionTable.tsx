import React, { useMemo, useState } from 'react';
import { Card, Table, Typography, Tag, Space, Button, Tooltip, Input } from 'antd';
import {
  CheckOutlined,
  DownloadOutlined,
  DeleteOutlined,
  ClearOutlined,
  FileAddOutlined,
  FilterOutlined,
  UploadOutlined,
  ThunderboltOutlined,
  EyeOutlined,
  EyeInvisibleOutlined,
  VerticalAlignBottomOutlined,
  SearchOutlined,
} from '@ant-design/icons';
import type { ColumnsType } from 'antd/es/table';
import type { ClientPosition, Tender } from '../../../lib/types';
import { PositionRowActions } from './PositionRowActions';
import { ClampedText } from './ClampedText';
import { renderStrikeRuns, renderStruck } from '../../../components/RichText/StrikeText';
import { IconSwap } from '../../../components/transitions';
import { useWorkspaceTabActions } from '../../../contexts/WorkspaceTabsContext';
import { HideOnPhone } from '../../../components/responsive/HideOnPhone';

const { Text } = Typography;

interface PositionTableProps {
  clientPositions: ClientPosition[];
  selectedTender: Tender | null;
  loading: boolean;
  copiedPositionId: string | null;
  copiedNotePositionId: string | null;
  selectedTargetIds: Set<string>;
  isBulkPasting: boolean;
  positionCounts: Record<string, { works: number; materials: number; total: number }>;
  currentTheme: string;
  leafPositionIndices: Set<string>;
  readOnly?: boolean;
  isFilterActive?: boolean;
  filterSelectedCount?: number;
  totalPositionsCount?: number;
  onRowClick: (record: ClientPosition, index: number) => void;
  onOpenAdditionalModal: (parentId: string, event: React.MouseEvent) => void;
  onCopyPosition: (positionId: string, event: React.MouseEvent) => void;
  onPastePosition: (positionId: string, event: React.MouseEvent) => void;
  onToggleSelection: (positionId: string, event: React.MouseEvent) => void;
  onBulkPaste: () => void;
  onCopyNote: (positionId: string, noteValue: string | null, event: React.MouseEvent) => void;
  onClearNote: (positionId: string, event: React.MouseEvent) => void;
  onPasteNote: (positionId: string, event: React.MouseEvent) => void;
  onBulkPasteNote: () => void;
  isDeleteSelectionMode?: boolean;
  selectedDeleteIds?: Set<string>;
  isBulkDeleting?: boolean;
  onStartDeleteSelection: (positionId: string, event: React.MouseEvent) => void;
  onToggleDeleteSelection?: (positionId: string, event: React.MouseEvent) => void;
  onCancelDeleteSelection?: () => void;
  onBulkDeleteBoqItems?: () => void;
  onDeleteAdditionalPosition: (positionId: string, positionName: string, event: React.MouseEvent) => void;
  isLevelChangeMode?: boolean;
  selectedLevelChangeIds?: Set<string>;
  isLevelChanging?: boolean;
  onStartLevelChange: (event: React.MouseEvent) => void;
  onToggleLevelChangeSelection?: (positionId: string, event: React.MouseEvent) => void;
  onCancelLevelChange?: () => void;
  onBulkLevelChange?: () => void;
  canChangeLevel?: boolean;
  isPositionDeleteMode?: boolean;
  selectedPositionDeleteIds?: Set<string>;
  isBulkPositionDeleting?: boolean;
  onStartPositionDeleteSelection?: (positionId: string, event: React.MouseEvent) => void;
  onTogglePositionDeleteSelection?: (positionId: string, event: React.MouseEvent) => void;
  onCancelPositionDeleteSelection?: () => void;
  onBulkDeletePositions?: () => void;
  canDeletePositions?: boolean;
  onExportToExcel: () => void;
  onMassImport?: () => void;
  onSmartImport?: () => void;
  searchQuery?: string;
  onSearchQueryChange?: (value: string) => void;
  tempSelectedPositionIds?: Set<string>;
  onToggleFilterCheckbox?: (positionId: string) => void;
  onApplyFilter?: () => void;
  onClearFilter?: () => void;
  showAllPositions?: boolean;
  onToggleShowAll?: () => void;
  tableScrollY?: number;
}

export const PositionTable: React.FC<PositionTableProps> = ({
  clientPositions,
  selectedTender,
  loading,
  copiedPositionId,
  copiedNotePositionId,
  selectedTargetIds,
  isBulkPasting,
  positionCounts,
  currentTheme,
  leafPositionIndices,
  readOnly,
  onRowClick,
  onOpenAdditionalModal,
  onCopyPosition,
  onPastePosition,
  onToggleSelection,
  onBulkPaste,
  onCopyNote,
  onClearNote,
  onPasteNote,
  onBulkPasteNote,
  isDeleteSelectionMode = false,
  selectedDeleteIds = new Set(),
  isBulkDeleting = false,
  onStartDeleteSelection,
  onToggleDeleteSelection,
  onCancelDeleteSelection,
  onBulkDeleteBoqItems,
  onDeleteAdditionalPosition,
  isLevelChangeMode = false,
  selectedLevelChangeIds = new Set(),
  isLevelChanging = false,
  onStartLevelChange,
  onToggleLevelChangeSelection,
  onCancelLevelChange,
  onBulkLevelChange,
  canChangeLevel = false,
  isPositionDeleteMode = false,
  selectedPositionDeleteIds = new Set(),
  isBulkPositionDeleting = false,
  onStartPositionDeleteSelection,
  onTogglePositionDeleteSelection,
  onCancelPositionDeleteSelection,
  onBulkDeletePositions,
  canDeletePositions = false,
  onExportToExcel,
  onMassImport,
  onSmartImport,
  searchQuery = '',
  onSearchQueryChange,
  isFilterActive = false,
  filterSelectedCount = 0,
  totalPositionsCount = 0,
  tempSelectedPositionIds = new Set(),
  onToggleFilterCheckbox,
  onApplyFilter,
  onClearFilter,
  showAllPositions = false,
  onToggleShowAll,
  tableScrollY = 600,
}) => {
  const { openPositionTab } = useWorkspaceTabActions();
  // Состояние для отслеживания открытой позиции
  const [expandedPositionId, setExpandedPositionId] = useState<string | null>(null);

  const columns: ColumnsType<ClientPosition> = useMemo(() => [
    {
      title: <div style={{ textAlign: 'center', whiteSpace: 'nowrap' }}>Фильтр</div>,
      key: 'filter_checkbox',
      width: 60,
      align: 'center',
      fixed: 'left',
      render: (_, record) => {
        // ДОП отбирается вместе со своей позицией — отдельно её не переключаем.
        const followsParent = Boolean(
          record.is_additional &&
          record.parent_position_id &&
          tempSelectedPositionIds.has(record.parent_position_id)
        );
        return (
          <Tag
            color={tempSelectedPositionIds.has(record.id) ? 'blue' : 'default'}
            title={followsParent ? 'ДОП отбирается вместе со своей позицией' : undefined}
            style={{
              cursor: readOnly ? 'not-allowed' : followsParent ? 'default' : 'pointer',
              margin: 0,
              opacity: readOnly ? 0.5 : 1,
              pointerEvents: readOnly ? 'none' : 'auto',
            }}
            onClick={(e) => {
              e.stopPropagation();
              if (followsParent) return;
              onToggleFilterCheckbox?.(record.id);
            }}
          >
            {tempSelectedPositionIds.has(record.id) ? <CheckOutlined /> : <span style={{ width: 14, display: 'inline-block' }}></span>}
          </Tag>
        );
      },
    },
    {
      title: <div style={{ textAlign: 'center' }}>№</div>,
      dataIndex: 'position_number',
      key: 'position_number',
      width: 50,
      align: 'center',
      fixed: 'left',
    },
    {
      title: <div style={{ textAlign: 'center' }}>Раздел / Наименование</div>,
      key: 'section_name',
      width: 400,
      fixed: 'left',
      render: (_, record) => {
        const isLeaf = leafPositionIndices.has(record.id);
        const sectionColor = isLeaf ? '#52c41a' : '#ff7875';
        const isAdditional = record.is_additional;
        const paddingLeft = isAdditional ? 20 : 0;
        const workName = renderStrikeRuns(record.rich_runs?.work_name, record.work_name);
        // Длинное наименование — 2 строки и троеточие: 2 строки (44px) укладываются
        // в минимальную высоту строки (48px у «Итого»), поэтому строка от имени не растёт.
        const nameClampProps = {
          rows: 2,
          title: workName,
          isDark: currentTheme === 'dark',
          style: { paddingLeft: `${paddingLeft}px` },
        };

        if (isLeaf && selectedTender) {
          return (
            <ClampedText {...nameClampProps}>
              {isAdditional ? (
                <Tag color="orange" style={{ marginRight: 8 }}>ДОП</Tag>
              ) : (
                record.item_no && (
                  <Text strong style={{ color: sectionColor, marginRight: 8 }}>
                    {record.item_no}
                  </Text>
                )
              )}
              <Text style={{ textDecoration: 'underline' }}>{workName}</Text>
            </ClampedText>
          );
        }

        return (
          <ClampedText {...nameClampProps}>
            {isAdditional ? (
              <Tag color="orange" style={{ marginRight: 8 }}>ДОП</Tag>
            ) : (
              record.item_no && (
                <Text strong style={{ color: sectionColor, marginRight: 8 }}>
                  {renderStrikeRuns(record.rich_runs?.item_no, record.item_no)}
                </Text>
              )
            )}
            <Text style={{ fontWeight: 700, fontFamily: 'Georgia, "Times New Roman", serif' }}>{workName}</Text>
          </ClampedText>
        );
      },
    },
    {
      title: <div style={{ textAlign: 'center' }}>Данные заказчика</div>,
      key: 'client_data',
      width: 250,
      render: (_, record) => (
        <div style={{ fontSize: 12 }}>
          {record.volume && (
            <div>
              <Text type="secondary">Кол-во: </Text>
              <Text strong>{renderStruck(record.rich_runs?.volume_struck, record.volume.toFixed(2))}</Text>
            </div>
          )}
          {record.unit_code && (
            <div>
              <Text type="secondary">Ед.изм.: </Text>
              <Text>{record.unit_code}</Text>
            </div>
          )}
          {record.client_note && (
            <div>
              <Text type="secondary">Примечание: </Text>
              <Tooltip
                title={record.client_note}
                color={currentTheme === 'dark' ? '#1f2937' : '#ffffff'}
                overlayInnerStyle={{ color: currentTheme === 'dark' ? '#e5e7eb' : '#111827', maxWidth: 360 }}
              >
                <div style={{ display: '-webkit-box', WebkitLineClamp: 2, WebkitBoxOrient: 'vertical', overflow: 'hidden', cursor: 'default', fontStyle: 'italic' }}>
                  {renderStrikeRuns(record.rich_runs?.client_note, record.client_note)}
                </div>
              </Tooltip>
            </div>
          )}
        </div>
      ),
    },
    {
      title: <div style={{ textAlign: 'center' }}>Данные ГП</div>,
      key: 'gp_data',
      width: 300,
      render: (_, record) => {
        const isLeaf = leafPositionIndices.has(record.id);

        return (
          <div style={{ fontSize: 12 }}>
            {isLeaf && (
              <div style={{ marginBottom: 4 }}>
                <Text type="secondary">Кол-во: </Text>
                <Text>{record.manual_volume?.toFixed(2) || '-'}</Text>
              </div>
            )}
            {isLeaf && record.unit_code && (
              <div style={{ marginBottom: 4 }}>
                <Text type="secondary">Ед.изм.: </Text>
                <Text>{record.unit_code}</Text>
              </div>
            )}
            <div>
              <Text type="secondary">Примечание: </Text>
              {record.manual_note ? (
                <Tooltip
                  title={record.manual_note}
                  color={currentTheme === 'dark' ? '#1f2937' : '#ffffff'}
                  overlayInnerStyle={{ color: currentTheme === 'dark' ? '#e5e7eb' : '#111827', maxWidth: 360 }}
                >
                  <div style={{ display: '-webkit-box', WebkitLineClamp: 2, WebkitBoxOrient: 'vertical', overflow: 'hidden', cursor: 'default' }}>
                    {record.manual_note}
                  </div>
                </Tooltip>
              ) : (
                <Text>-</Text>
              )}
            </div>
          </div>
        );
      },
    },
    {
      title: <div style={{ textAlign: 'center' }}>Итого</div>,
      key: 'total',
      width: 110,
      align: 'center',
      render: (_, record) => {
        const isLeaf = leafPositionIndices.has(record.id);
        const counts = positionCounts[record.id] || { works: 0, materials: 0, total: 0 };
        const total = counts.total; // Используем реальную сумму из boq_items
        const isExpanded = expandedPositionId === record.id;

        return (
          <div style={{ display: 'flex', alignItems: 'center', gap: 4, width: '100%', minHeight: '48px' }}>
            {/* Пустой div для баланса слева */}
            <div style={{ flex: 1, minWidth: 0 }} />

            {/* ЦЕНТР: Счетчики и сумма */}
            {(counts.works > 0 || counts.materials > 0) && (
              <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 2 }}>
                {/* Сумма */}
                {total !== 0 && (
                  <Text
                    style={{
                      fontWeight: 600,
                      fontSize: 15,
                      color: currentTheme === 'dark' ? '#52c41a' : '#389e0d',
                    }}
                  >
                    {Math.round(total).toLocaleString('ru-RU')}
                  </Text>
                )}
                {/* Счётчики */}
                <div style={{ display: 'flex', gap: 8, fontSize: 13 }}>
                  <span>
                    Р: <span style={{ color: '#ff9800', fontWeight: 600 }}>{counts.works}</span>
                  </span>
                  <span>
                    М: <span style={{ color: '#1890ff', fontWeight: 600 }}>{counts.materials}</span>
                  </span>
                </div>
              </div>
            )}

            {/* СПРАВА: Кнопки действий */}
            <PositionRowActions
              record={record}
              isLeaf={isLeaf}
              isExpanded={isExpanded}
              currentTheme={currentTheme}
              readOnly={readOnly}
              copiedPositionId={copiedPositionId}
              copiedNotePositionId={copiedNotePositionId}
              selectedTargetIds={selectedTargetIds}
              isDeleteSelectionMode={isDeleteSelectionMode}
              selectedDeleteIds={selectedDeleteIds}
              isLevelChangeMode={isLevelChangeMode}
              selectedLevelChangeIds={selectedLevelChangeIds}
              isPositionDeleteMode={isPositionDeleteMode}
              selectedPositionDeleteIds={selectedPositionDeleteIds}
              canChangeLevel={canChangeLevel}
              canDeletePositions={canDeletePositions}
              onToggleSelection={onToggleSelection}
              onToggleDeleteSelection={onToggleDeleteSelection}
              onToggleLevelChangeSelection={onToggleLevelChangeSelection}
              onTogglePositionDeleteSelection={onTogglePositionDeleteSelection}
              onCopyPosition={onCopyPosition}
              onCopyNote={onCopyNote}
              onClearNote={onClearNote}
              onOpenAdditionalModal={onOpenAdditionalModal}
              onDeleteAdditionalPosition={onDeleteAdditionalPosition}
              onStartDeleteSelection={onStartDeleteSelection}
              onStartLevelChange={onStartLevelChange}
              onStartPositionDeleteSelection={onStartPositionDeleteSelection}
              onToggleExpanded={() => setExpandedPositionId(isExpanded ? null : record.id)}
            />
          </div>
        );
      },
    },
  // selectedTender is intentionally excluded; adding it would cause excessive column recomputation
  // eslint-disable-next-line react-hooks/exhaustive-deps
  ], [
    positionCounts,
    leafPositionIndices,
    copiedPositionId,
    copiedNotePositionId,
    selectedTargetIds,
    currentTheme,
    expandedPositionId,
    readOnly,
    tempSelectedPositionIds,
    onToggleFilterCheckbox,
    onOpenAdditionalModal,
    onDeleteAdditionalPosition,
    onCopyPosition,
    onPastePosition,
    onToggleSelection,
    onCopyNote,
    onClearNote,
    onPasteNote,
    isDeleteSelectionMode,
    selectedDeleteIds,
    onToggleDeleteSelection,
    onStartDeleteSelection,
    isLevelChangeMode,
    selectedLevelChangeIds,
    onToggleLevelChangeSelection,
    onStartLevelChange,
    canChangeLevel,
    isPositionDeleteMode,
    selectedPositionDeleteIds,
    onTogglePositionDeleteSelection,
    onStartPositionDeleteSelection,
    canDeletePositions,
  ]);

  return (
    <Card
      bordered={false}
      title={
        isFilterActive ? (
          <Tag color="blue">
            Показано {filterSelectedCount} из {totalPositionsCount}
          </Tag>
        ) : undefined
      }
      extra={
        <Space>
          <Input
            allowClear
            value={searchQuery}
            onChange={(event) => onSearchQueryChange?.(event.target.value)}
            placeholder="Поиск по номеру и наименованию"
            prefix={<SearchOutlined />}
            style={{ width: 320 }}
          />
          {/* Кнопки фильтра */}
          {!isFilterActive && tempSelectedPositionIds.size > 0 && (
            <Button type="primary" icon={<FilterOutlined />} onClick={onApplyFilter} disabled={readOnly}>
              Скрыть невыбранные строки ({tempSelectedPositionIds.size})
            </Button>
          )}
          {isFilterActive && (
            <>
              <Button
                icon={
                  <IconSwap
                    state={showAllPositions ? 'b' : 'a'}
                    iconA={<EyeOutlined />}
                    iconB={<EyeInvisibleOutlined />}
                  />
                }
                onClick={onToggleShowAll}
                type={showAllPositions ? 'primary' : 'default'}
              >
                {showAllPositions ? 'Скрыть невыбранные' : 'Отобразить все строки'}
              </Button>
              <Button icon={<FilterOutlined />} onClick={onApplyFilter} disabled={readOnly}>
                Обновить фильтр
              </Button>
              <Button onClick={onClearFilter} disabled={readOnly}>Отменить фильтр</Button>
            </>
          )}
          {/* Существующие кнопки */}
          {copiedPositionId && selectedTargetIds.size > 0 && (
            <Button type="primary" icon={<CheckOutlined />} onClick={onBulkPaste} loading={isBulkPasting} disabled={loading || readOnly}>
              Вставить работы и материалы ({selectedTargetIds.size})
            </Button>
          )}
          {copiedNotePositionId && selectedTargetIds.size > 0 && (
            <Button type="primary" icon={<FileAddOutlined />} onClick={onBulkPasteNote} loading={isBulkPasting} disabled={loading || readOnly}>
              Вставить примечание ({selectedTargetIds.size})
            </Button>
          )}
          {isDeleteSelectionMode && (
            <>
              {selectedDeleteIds.size > 0 && (
                <Button type="primary" danger icon={<ClearOutlined />} onClick={onBulkDeleteBoqItems} loading={isBulkDeleting} disabled={loading || readOnly}>
                  Удалить работы и материалы ({selectedDeleteIds.size})
                </Button>
              )}
              <Button onClick={onCancelDeleteSelection}>Отменить выбор</Button>
            </>
          )}
          {isLevelChangeMode && (
            <>
              {selectedLevelChangeIds.size > 0 && (
                <Button type="primary" icon={<VerticalAlignBottomOutlined />} onClick={onBulkLevelChange} loading={isLevelChanging} disabled={loading || readOnly}>
                  Понизить уровень ({selectedLevelChangeIds.size})
                </Button>
              )}
              <Button onClick={onCancelLevelChange}>Отменить выбор</Button>
            </>
          )}
          {isPositionDeleteMode && (
            <>
              {selectedPositionDeleteIds.size > 0 && (
                <Button type="primary" danger icon={<DeleteOutlined />} onClick={onBulkDeletePositions} loading={isBulkPositionDeleting} disabled={loading || readOnly}>
                  Удалить строки заказчика ({selectedPositionDeleteIds.size})
                </Button>
              )}
              <Button onClick={onCancelPositionDeleteSelection}>Отменить выбор</Button>
            </>
          )}
          <HideOnPhone>
            <Button
              icon={<UploadOutlined />}
              onClick={onMassImport}
              disabled={!selectedTender || loading || readOnly}
            >
              Импорт из Excel
            </Button>
          </HideOnPhone>
          <HideOnPhone>
            <Button
              icon={<ThunderboltOutlined />}
              onClick={onSmartImport}
              disabled={!selectedTender || loading || readOnly}
            >
              Умный импорт
            </Button>
          </HideOnPhone>
          <HideOnPhone>
            <Button icon={<DownloadOutlined />} onClick={onExportToExcel} disabled={!selectedTender || loading}>
              Экспорт в Excel
            </Button>
          </HideOnPhone>
        </Space>
      }
      styles={{ body: { padding: 0 } }}
      style={{ marginTop: 24, position: 'sticky', top: 0, zIndex: 10 }}
    >
      <Table
        columns={columns}
        dataSource={clientPositions}
        rowKey="id"
        loading={loading}
        rowClassName={(record) => {
          if (copiedPositionId === record.id) return 'copied-row';
          if (isDeleteSelectionMode && selectedDeleteIds.has(record.id)) return 'delete-selected-row';
          if (isPositionDeleteMode && selectedPositionDeleteIds.has(record.id)) return 'delete-selected-row';
          return '';
        }}
        onRow={(record, index) => {
          const isLeaf = leafPositionIndices.has(record.id);
          return {
            onClick: () => onRowClick(record, index!),
            onMouseUp: (e: React.MouseEvent) => {
              if (e.button === 1 && isLeaf && selectedTender) {
                e.preventDefault();
                e.stopPropagation();
                // Средний клик — открываем фоновой внутренней вкладкой (без навигации)
                openPositionTab(
                  {
                    positionId: record.id,
                    tenderId: selectedTender.id,
                    title: record.position_number != null ? `№ ${record.position_number}` : 'Позиция',
                  },
                  { background: true },
                );
              }
            },
            style: {
              cursor: isLeaf ? 'pointer' : 'default',
              opacity: (showAllPositions && isFilterActive && !tempSelectedPositionIds.has(record.id)) ? 0.5 : 1,
              backgroundColor: (isDeleteSelectionMode && selectedDeleteIds.has(record.id))
                ? (currentTheme === 'dark' ? 'rgba(255, 77, 79, 0.15)' : 'rgba(255, 77, 79, 0.08)')
                : (isPositionDeleteMode && selectedPositionDeleteIds.has(record.id))
                ? (currentTheme === 'dark' ? 'rgba(255, 77, 79, 0.15)' : 'rgba(255, 77, 79, 0.08)')
                : (isLevelChangeMode && selectedLevelChangeIds.has(record.id))
                ? (currentTheme === 'dark' ? 'rgba(24, 144, 255, 0.15)' : 'rgba(24, 144, 255, 0.08)')
                : undefined,
            },
          };
        }}
        pagination={false}
        scroll={{ x: 1200, y: tableScrollY }}
        virtual
        size="small"
      />
    </Card>
  );
};
