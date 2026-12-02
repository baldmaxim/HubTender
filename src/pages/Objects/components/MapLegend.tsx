import type { FC } from 'react';
import { OBJECT_KIND_LABELS } from '../utils/objectKind';
import type { ObjectKind } from '../utils/objectKind';
import { STATUS_LABELS } from '../utils/status';
import { Glyph } from './Glyph';
import styles from './ObjectsMap.module.css';
import tenderStyles from './TenderLayer.module.css';

interface IMapLegendProps {
  /** Типы, которые есть на карте (в порядке легенды). */
  kinds: readonly ObjectKind[];
  /** На карте есть тендеры / выигранные тендеры. */
  hasTenders: boolean;
  hasWonTenders: boolean;
}

/** Легенда карты: цвет — статус, значок внутри капли — тип объекта. */
export const MapLegend: FC<IMapLegendProps> = ({ kinds, hasTenders, hasWonTenders }) => (
  <div className={styles.legend}>
    <div className={styles.legendRow}>
      <span className={styles.legendItem}>
        <i className={`${styles.legendDot} ${styles.dotCurrent}`} />
        {STATUS_LABELS.current}
      </span>
      <span className={styles.legendItem}>
        <i className={`${styles.legendDot} ${styles.dotArchive}`} />
        Построенные
      </span>
    </div>
    {kinds.length > 0 && (
      <div className={styles.legendRow}>
        {kinds.map((kind) => (
          <span key={kind} className={styles.legendItem}>
            <Glyph name={kind} size={14} />
            {OBJECT_KIND_LABELS[kind]}
          </span>
        ))}
      </div>
    )}
    {(hasTenders || hasWonTenders) && (
      <div className={tenderStyles.legendTenders}>
        {hasTenders && (
          <span className={styles.legendItem}>
            <i className={`${tenderStyles.legendDot} ${tenderStyles.dotTender}`} />
            Тендер
          </span>
        )}
        {hasWonTenders && (
          <span className={styles.legendItem}>
            <i className={`${tenderStyles.legendDot} ${tenderStyles.dotWon}`} />
            Тендер — выиграли
          </span>
        )}
      </div>
    )}
  </div>
);
