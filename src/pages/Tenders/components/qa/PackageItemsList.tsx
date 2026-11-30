import { FC, useEffect, useState } from 'react';
import { Skeleton } from 'antd';
import { fetchQaPackage, getQaPackageErrorMessage } from '../../../../lib/api/tenderQaPackages';
import type { IQaPackage, IQaPackageItem } from '../../../../lib/api/tenderQaPackages.types';
import styles from './qaPackages.module.css';

interface IPackageItemsListProps {
  items: IQaPackageItem[];
}

/** Состав пакета: № на форме, В-N, текст снимка (как ушёл заказчику). */
export const PackageItemsList: FC<IPackageItemsListProps> = ({ items }) => (
  <ul className={styles.itemList}>
    {items.map((item) => (
      <li key={`${item.form_no}-${item.question_id}`} className={styles.item}>
        <span>
          <strong>№ {item.form_no}</strong> · В-{item.question_seq}
          {item.version_no > 1 ? ` (версия ${item.version_no})` : ''}
          {item.active ? '' : ' · не действует'}
        </span>
        {item.ref_snapshot ? <span className={styles.muted}>{item.ref_snapshot}</span> : null}
        <span className={styles.pre}>{item.text_snapshot}</span>
      </li>
    ))}
  </ul>
);

interface IPackageItemsLoaderProps {
  tenderNumber: string;
  pkg: IQaPackage;
}

/** Состав пакета: из списка, а если там пусто — догружается карточкой пакета. */
export const PackageItemsLoader: FC<IPackageItemsLoaderProps> = ({ tenderNumber, pkg }) => {
  const [items, setItems] = useState<IQaPackageItem[]>(pkg.items);
  const [loading, setLoading] = useState(pkg.items.length === 0 && pkg.items_count > 0);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (pkg.items.length > 0 || pkg.items_count === 0) return undefined;
    let cancelled = false;
    fetchQaPackage(tenderNumber, pkg.id)
      .then((full) => {
        if (!cancelled) setItems(full.items);
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(getQaPackageErrorMessage(err));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [tenderNumber, pkg.id, pkg.items, pkg.items_count]);

  if (loading) return <Skeleton active paragraph={{ rows: 2 }} title={false} />;
  if (error) return <span className={styles.muted}>Не удалось загрузить состав: {error}</span>;
  if (items.length === 0) return <span className={styles.muted}>Состав пуст</span>;
  return <PackageItemsList items={items} />;
};
