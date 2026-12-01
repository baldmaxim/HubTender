import { memo } from 'react';
import type { FC, KeyboardEvent } from 'react';
import { Empty, Spin, Tag } from 'antd';
import type { ITenderBsmItem } from '../../../lib/api/tenderBsm';
import { getMaterialTypeStyle } from '../../Bsm/utils/bsmStyles';
import { formatRu, formatRu2 } from '../../../utils/format/currency';
import { useIncrementalRender } from '../../../hooks/useIncrementalRender';
import { getItemCostLabel, getItemSum, isHttpUrl } from '../tenderBsmHelpers';
import styles from '../TenderBsm.module.css';

interface ITenderBsmCardProps {
  item: ITenderBsmItem;
  onSelect: (item: ITenderBsmItem) => void;
}

/** Карточка строки БСМ; тап открывает форму правки. */
const TenderBsmCard: FC<ITenderBsmCardProps> = memo(({ item, onSelect }) => {
  const sum = getItemSum(item);
  const typeStyle = item.material_type ? getMaterialTypeStyle(item.material_type) : null;
  const link = item.quote_link?.trim() ?? '';

  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      onSelect(item);
    }
  };

  return (
    <div
      className={styles.card}
      role="button"
      tabIndex={0}
      onClick={() => onSelect(item)}
      onKeyDown={handleKeyDown}
    >
      <div className={styles.cardName}>{item.name}</div>
      <div className={styles.cardCost}>{getItemCostLabel(item)}</div>
      <div className={styles.cardPrice}>
        {item.unit_code || '—'} · {formatRu2(item.price_per_unit)} ₽
      </div>
      {sum !== null && <div className={styles.cardSum}>Сумма: {formatRu(sum)} ₽</div>}
      {link &&
        (isHttpUrl(link) ? (
          <a
            className={styles.cardLink}
            href={link}
            target="_blank"
            rel="noopener noreferrer"
            onClick={(e) => e.stopPropagation()}
          >
            {link}
          </a>
        ) : (
          <div className={styles.cardCost}>{link}</div>
        ))}
      {typeStyle && item.material_type && (
        <div className={styles.cardTag}>
          <Tag style={{ backgroundColor: typeStyle.backgroundColor, color: typeStyle.color, border: 'none', margin: 0, fontSize: 11 }}>
            {item.material_type}
          </Tag>
        </div>
      )}
    </div>
  );
});
TenderBsmCard.displayName = 'TenderBsmCard';

interface ITenderBsmCardListProps {
  items: ITenderBsmItem[];
  loading: boolean;
  onSelect: (item: ITenderBsmItem) => void;
}

/** Карточки БСМ для телефона. Инкрементальный рендер: на крупном тендере не строим все карточки разом. */
export const TenderBsmCardList: FC<ITenderBsmCardListProps> = memo(({ items, loading, onSelect }) => {
  const { visible, sentinelRef, hasMore } = useIncrementalRender(items);

  if (loading) {
    return (
      <div className={styles.cardState}>
        <Spin />
      </div>
    );
  }
  if (items.length === 0) {
    return <Empty description="Нет строк по фильтру" className={styles.cardState} />;
  }

  return (
    <div className={styles.cardList}>
      {visible.map((item) => (
        <TenderBsmCard key={item.id} item={item} onSelect={onSelect} />
      ))}
      {hasMore && <div ref={sentinelRef} className={styles.sentinel} />}
    </div>
  );
});
TenderBsmCardList.displayName = 'TenderBsmCardList';
