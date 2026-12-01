import type { FC } from 'react';
import { Card, Col, Row, Select, Typography } from 'antd';
import { TenderTileCard } from '../../../components/TenderTileCard';
import { useIsMobile } from '../../../hooks/useIsMobile';
import type { Tender, TenderOption } from '../../Bsm/types';
import styles from '../TenderBsm.module.css';

const { Title, Text } = Typography;

interface ITenderBsmSelectionScreenProps {
  tenders: Tender[];
  selectedTenderTitle: string | null;
  selectedVersion: number | null;
  getTenderTitles: () => TenderOption[];
  getVersionsForTitle: (title: string) => { value: number; label: string }[];
  onTenderTitleChange: (title?: string) => void;
  onVersionChange: (version: number) => void;
  onTenderSelect: (tender: Tender) => void;
}

/** Экран выбора тендера для БСМ. */
export const TenderBsmSelectionScreen: FC<ITenderBsmSelectionScreenProps> = ({
  tenders,
  selectedTenderTitle,
  selectedVersion,
  getTenderTitles,
  getVersionsForTitle,
  onTenderTitleChange,
  onVersionChange,
  onTenderSelect,
}) => {
  const { isPhoneDevice } = useIsMobile();

  return (
    <Card bordered={false} className={styles.selectionCard}>
      <div className={styles.selection}>
        {/* На телефоне заголовок уже есть в шапке приложения — не дублируем. */}
        {!isPhoneDevice && (
          <Title level={3} className={styles.selectionTitle}>
            БСМ — базовая стоимость материалов
          </Title>
        )}
        <Text type="secondary" className={styles.selectionHint}>
          Выберите тендер для просмотра базовой стоимости материалов
        </Text>
        <div className={styles.selectionControls}>
          <Select
            className={`tender-select ${styles.selectionTender}`}
            placeholder="Выберите тендер"
            value={selectedTenderTitle}
            onChange={onTenderTitleChange}
            showSearch
            optionFilterProp="label"
            filterOption={(input, option) => (option?.label ?? '').toLowerCase().includes(input.toLowerCase())}
            options={getTenderTitles()}
            size="large"
          />
          {selectedTenderTitle && (
            <Select
              className={styles.selectionVersion}
              placeholder="Выберите версию"
              value={selectedVersion}
              onChange={onVersionChange}
              options={getVersionsForTitle(selectedTenderTitle)}
              size="large"
            />
          )}
        </div>

        {tenders.length > 0 && (
          <div className={styles.selectionTiles}>
            <Text type="secondary" className={styles.selectionTilesHint}>
              Или выберите из списка:
            </Text>
            <Row gutter={isPhoneDevice ? [8, 8] : [16, 16]} justify="center">
              {tenders
                .filter((t) => !t.is_archived)
                .slice(0, 6)
                .map((tender) => (
                  <Col key={tender.id}>
                    <TenderTileCard tender={tender} allTenders={tenders} onClick={() => onTenderSelect(tender)} />
                  </Col>
                ))}
            </Row>
          </div>
        )}
      </div>
    </Card>
  );
};
