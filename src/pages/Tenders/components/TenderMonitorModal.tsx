import React, { useEffect, useMemo, useState } from 'react';
import { Modal, Space, Tag, Typography } from 'antd';
import { useNavigate } from 'react-router-dom';
import { CloseOutlined, EditOutlined, LoadingOutlined, PhoneOutlined, SaveOutlined } from '@ant-design/icons';
import type {
  ConstructionScope,
  TenderRegistryWithRelations,
  TenderStatus,
} from '../../../lib/types';
import { useTheme } from '../../../contexts/ThemeContext';
import { useIsMobile } from '../../../hooks/useIsMobile';
import { useHorizontalSwipe } from '../../../hooks/useHorizontalSwipe';
import {
  getChronologyItems,
  getDashboardStatus,
  getPackageItems,
  getStatusBadgeStyle,
  getTenderStatusDisplayLabel,
  shouldShowCallAction,
} from '../utils/tenderMonitor';
import { getTenderControlVars, getTenderMonitorPalette } from '../utils/tenderMonitorTheme';
import { SENT_STATUS_VALUE } from '../utils/tenderMonitorDraft';
import { useTenderMonitorEdit } from '../hooks/useTenderMonitorEdit';
import { TenderMonitorInfo } from './TenderMonitorInfo';
import { TenderQaSummary } from './qa/TenderQaSummary';
import { TenderKpTab } from './kp/TenderKpTab';
import {
  ChronologyEditor,
  PackageEditor,
  ReadOnlyChronologySection,
  ReadOnlyPackageSection,
} from './TenderMonitorTabs';

const { Text } = Typography;

export type ModalTab = 'info' | 'timeline' | 'package' | 'qa' | 'kp';

interface TenderMonitorModalProps {
  open: boolean;
  tender: TenderRegistryWithRelations | null;
  initialTab?: ModalTab;
  statuses: TenderStatus[];
  constructionScopes: ConstructionScope[];
  onClose: () => void;
  onQuickCall?: (tender: TenderRegistryWithRelations) => Promise<void> | void;
  onUpdate: () => Promise<void> | void;
  /** Режим «только просмотр» — скрывает «Редактировать» и кнопку звонка (Генеральный директор, телефон) */
  readOnly?: boolean;
}

export const TenderMonitorModal: React.FC<TenderMonitorModalProps> = ({
  open,
  tender,
  initialTab = 'info',
  statuses,
  constructionScopes,
  onClose,
  onQuickCall,
  onUpdate,
  readOnly,
}) => {
  const { theme } = useTheme();
  const navigate = useNavigate();
  const { isPhoneDevice } = useIsMobile();
  const palette = getTenderMonitorPalette(theme === 'dark');
  const [activeTab, setActiveTab] = useState<ModalTab>(initialTab);
  // Плавная смена «просмотр ↔ редактирование»; при открытии окна — без неё, у окна своя анимация.
  const [animateMode, setAnimateMode] = useState(false);
  // «Вопросы» монтируются при первом открытии вкладки (для этого тендера) и не участвуют в черновике.
  const [qaMountedFor, setQaMountedFor] = useState<string | null>(null);
  // «КП» — так же: грузятся при первом открытии вкладки.
  const [kpMountedFor, setKpMountedFor] = useState<string | null>(null);
  const edit = useTenderMonitorEdit({ tender, open, statuses, onUpdate });
  const { draft, editing } = edit;

  const modalTabKeys: ModalTab[] = ['info', 'timeline', 'package', 'qa', 'kp'];
  const goToTabOffset = (delta: number) => {
    const index = modalTabKeys.indexOf(activeTab);
    // Циклический переход по вкладкам модалки (последняя↔первая в обе стороны).
    const next = ((index + delta) % modalTabKeys.length + modalTabKeys.length) % modalTabKeys.length;
    if (next !== index) {
      setActiveTab(modalTabKeys[next]);
    }
  };
  const contentSwipe = useHorizontalSwipe({
    onSwipeLeft: () => goToTabOffset(1),
    onSwipeRight: () => goToTabOffset(-1),
  });

  useEffect(() => {
    if (open) {
      setActiveTab(initialTab);
    }
  }, [initialTab, open, tender?.id]);

  useEffect(() => {
    if (!open) setQaMountedFor(null);
    else if (activeTab === 'qa' && tender) setQaMountedFor(tender.id);
    if (!open) setKpMountedFor(null);
    else if (activeTab === 'kp' && tender) setKpMountedFor(tender.id);
  }, [open, activeTab, tender]);

  const chronologyItems = useMemo(() => (tender ? getChronologyItems(tender) : []), [tender]);
  const packageItems = useMemo(() => (tender ? getPackageItems(tender) : []), [tender]);

  if (!tender) {
    return null;
  }

  const dashboardStatus = getDashboardStatus(tender);
  const statusStyle = getStatusBadgeStyle(dashboardStatus, palette);
  const canQuickCall = shouldShowCallAction(tender);

  const scopeOptions = constructionScopes.map((scope) => ({
    value: scope.id,
    label: scope.name,
  }));

  const statusOptions = [
    { value: SENT_STATUS_VALUE, label: 'Направлено' },
    ...statuses.map((status) => ({ value: status.id, label: status.name })),
  ];

  const handleClose = () => {
    setAnimateMode(false);
    onClose();
  };

  // Окно закрываем до перехода: модалка живёт в портале и иначе осталась бы поверх новой страницы.
  const openQaPage = (tenderNumber: string) => {
    handleClose();
    navigate(`/tender-qa?tender=${encodeURIComponent(tenderNumber)}`);
  };

  const startEdit = () => {
    setAnimateMode(true);
    edit.startEdit();
  };

  const cancelEdit = () => {
    setAnimateMode(true);
    edit.cancelEdit();
  };

  const handleSave = async () => {
    setAnimateMode(true);
    if ((await edit.save()) === 'invalid') {
      setActiveTab('info');
    }
  };
  const submit = () => void handleSave();

  // Скрытая вкладка — без CSS-переходов: у antd-полей transition: all, и visibility: hidden
  // иначе срабатывает через 0,2 с — поля прошлой вкладки мелькают поверх новой.
  const panelClassName = (tab: ModalTab) => (activeTab === tab ? undefined : 'tm-modal-panel--inactive');
  const panelStyle = (tab: ModalTab): React.CSSProperties => ({
    gridArea: '1 / 1',
    minWidth: 0,
    visibility: activeTab === tab ? 'visible' : 'hidden',
    pointerEvents: activeTab === tab ? undefined : 'none',
  });

  return (
    <Modal
      open={open}
      onCancel={handleClose}
      // При редактировании окно закрывается только кнопкой: промах мимо окна или Esc не теряют правки.
      maskClosable={!editing}
      keyboard={!editing}
      footer={null}
      closeIcon={null}
      width={860}
      centered
      styles={{
        content: {
          background: palette.cardBg,
          border: `1px solid ${palette.warningBorder}`,
          borderRadius: 14,
          padding: 0,
          overflow: 'hidden',
        },
        body: {
          padding: 0,
        },
        mask: {
          backdropFilter: 'blur(4px)',
        },
      }}
    >
      <div
        style={
          {
            padding: '18px 18px 14px',
            borderRight: `3px solid ${palette.warning}`,
            // Кнопки окна (.tm-btn) — как кнопки страницы: фон секции, тонкая рамка, золотой акцент.
            ...getTenderControlVars(palette),
          } as React.CSSProperties
        }
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'flex-start' }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
              <div
                style={{
                  color: palette.title,
                  fontSize: 18,
                  lineHeight: 1.2,
                  fontWeight: 700,
                  letterSpacing: '0.01em',
                }}
              >
                {tender.title}
              </div>
              <Tag style={{ margin: 0, paddingInline: 8, fontSize: 11, lineHeight: '18px', ...statusStyle }}>
                {getTenderStatusDisplayLabel(tender)}
              </Tag>
            </div>
            <Text style={{ color: palette.muted, display: 'block', marginTop: 6, fontSize: 11 }}>
              {(tender.construction_scope?.name || 'Объект') + ' · ' + (tender.client_name || 'Клиент не указан')}
            </Text>
          </div>

          <Space size={6}>
            {editing ? (
              <>
                <button type="button" className="tm-btn" onClick={cancelEdit} disabled={edit.saving}>
                  Отмена
                </button>
                <button
                  type="button"
                  className="tm-btn tm-btn--accent"
                  onClick={submit}
                  disabled={edit.saving}
                  aria-busy={edit.saving || undefined}
                >
                  {edit.saving ? <LoadingOutlined aria-hidden /> : <SaveOutlined aria-hidden />}
                  Сохранить
                </button>
              </>
            ) : (
              <>
                {canQuickCall && onQuickCall && !readOnly ? (
                  <button type="button" className="tm-btn tm-btn--danger" onClick={() => void onQuickCall(tender)}>
                    <PhoneOutlined aria-hidden />
                    Позвонить
                  </button>
                ) : null}
                {!readOnly && activeTab !== 'qa' && activeTab !== 'kp' ? (
                  <button type="button" className="tm-btn" onClick={startEdit}>
                    <EditOutlined aria-hidden />
                    Редактировать
                  </button>
                ) : null}
              </>
            )}
            <button type="button" className="tm-btn tm-btn--icon" onClick={handleClose} aria-label="Закрыть">
              <CloseOutlined aria-hidden />
            </button>
          </Space>
        </div>

        <div className="tm-tabs tm-tabs--modal">
          {[
            { key: 'info' as const, label: 'Информация', count: null },
            { key: 'timeline' as const, label: 'Хронология', count: chronologyItems.length },
            { key: 'package' as const, label: 'Тендерный пакет', count: packageItems.length },
            { key: 'qa' as const, label: 'Вопросы', count: null },
            { key: 'kp' as const, label: 'КП', count: null },
          ].map((tab) => (
            <button
              key={tab.key}
              type="button"
              className={activeTab === tab.key ? 'tm-tab tm-tab--active' : 'tm-tab'}
              aria-pressed={activeTab === tab.key}
              onClick={() => setActiveTab(tab.key)}
            >
              {tab.label}
              {tab.count !== null ? <span className="tm-tab__count">{tab.count}</span> : null}
            </button>
          ))}
        </div>

        <div
          {...(isPhoneDevice && activeTab !== 'qa' && activeTab !== 'kp' ? contentSwipe : {})}
          style={{ paddingTop: 14, ...(isPhoneDevice && activeTab !== 'qa' && activeTab !== 'kp' ? { touchAction: 'pan-y' as const } : {}) }}
        >
          {/* Все три панели рендерятся всегда и накладываются в одну grid-ячейку:
              высота окна = самой высокой (Информация), активная видна и прижата к верху — окно не «прыгает». */}
          <div
            key={editing ? 'edit' : 'view'}
            className={animateMode ? 'tm-view-enter' : undefined}
            style={{ display: activeTab === 'qa' || activeTab === 'kp' ? 'none' : 'grid', gridTemplateColumns: '1fr', alignItems: 'start' }}
          >
            <div className={panelClassName('info')} style={panelStyle('info')}>
              <TenderMonitorInfo
                tender={tender}
                palette={palette}
                isPhone={isPhoneDevice}
                draft={draft?.info ?? null}
                scopeOptions={scopeOptions}
                statusOptions={statusOptions}
                onChange={edit.updateInfo}
                onSubmit={submit}
              />
            </div>

            <div className={panelClassName('timeline')} style={panelStyle('timeline')}>
              {draft ? (
                <ChronologyEditor rows={draft.chronology} palette={palette} onChange={edit.updateChronology} onSubmit={submit} />
              ) : (
                <ReadOnlyChronologySection items={chronologyItems} palette={palette} />
              )}
            </div>

            <div className={panelClassName('package')} style={panelStyle('package')}>
              {draft ? (
                <PackageEditor rows={draft.packageItems} palette={palette} onChange={edit.updatePackageItems} onSubmit={submit} />
              ) : (
                <ReadOnlyPackageSection items={packageItems} palette={palette} />
              )}
            </div>
          </div>

          {/* «Вопросы» — вне общей grid-ячейки (иначе высота панели растянет окно на других вкладках). */}
          {qaMountedFor === tender.id ? (
            <div style={activeTab === 'qa' ? undefined : { display: 'none' }}>
              <TenderQaSummary registryId={tender.id} onOpen={openQaPage} />
            </div>
          ) : null}
          {kpMountedFor === tender.id ? (
            <div style={activeTab === 'kp' ? undefined : { display: 'none' }}>
              <TenderKpTab tenderNumber={tender.tender_number?.trim() || null} />
            </div>
          ) : null}
        </div>
      </div>
    </Modal>
  );
};

export default TenderMonitorModal;
