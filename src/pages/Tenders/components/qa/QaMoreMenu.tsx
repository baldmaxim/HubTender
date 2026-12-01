import { FC } from 'react';
import { Button, Dropdown } from 'antd';
import type { MenuProps } from 'antd';
import { MoreOutlined } from '@ant-design/icons';
import styles from './qaQuestions.module.css';

interface IQaMoreMenuProps {
  items: MenuProps['items'];
}

/** Кнопка «⋯» тулбара списка вопросов. */
export const QaMoreMenu: FC<IQaMoreMenuProps> = ({ items }) => (
  <Dropdown menu={{ items }} trigger={['click']} placement="bottomRight" overlayClassName={styles.menuPopup}>
    <Button icon={<MoreOutlined />} className={styles.iconBtn} aria-label="Ещё действия" />
  </Dropdown>
);
