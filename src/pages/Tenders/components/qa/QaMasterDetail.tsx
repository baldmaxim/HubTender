import { FC, ReactNode } from 'react';
import styles from './qaPage.module.css';

interface IQaMasterDetailProps {
  /** true — список и карточка рядом; false — одно из двух (карточка вместо списка). */
  split: boolean;
  /** Выбрана ли запись (на узком экране решает, что показать). */
  hasDetail: boolean;
  list: ReactNode;
  detail: ReactNode;
  placeholder: string;
}

/**
 * Список слева и карточка справа. Обе части прокручиваются независимо. Список остаётся
 * смонтированным и под карточкой (на узком экране он просто скрыт) — фильтры и прокрутка не теряются.
 */
export const QaMasterDetail: FC<IQaMasterDetailProps> = ({ split, hasDetail, list, detail, placeholder }) => (
  <div className={`${styles.split} ${split ? styles.splitWide : ''}`}>
    <div className={`${styles.pane} ${!split && hasDetail ? styles.paneHidden : ''}`}>{list}</div>
    {split || hasDetail ? (
      <div className={`${styles.pane} ${styles.detailPane}`} data-qa-detail>
        {hasDetail ? detail : <div className={styles.placeholder}>{placeholder}</div>}
      </div>
    ) : null}
  </div>
);
