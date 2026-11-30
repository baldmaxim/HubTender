import { FC, ReactNode } from 'react';
import styles from './qa.module.css';

interface IQaBlockProps {
  title: string;
  extra?: ReactNode;
  children: ReactNode;
}

/** Блок карточки с заголовком. */
export const QaBlock: FC<IQaBlockProps> = ({ title, extra, children }) => (
  <section className={styles.block}>
    <div className={styles.blockHead}>
      <h4 className={styles.blockTitle}>{title}</h4>
      {extra}
    </div>
    {children}
  </section>
);
