import dayjs from 'dayjs';
import type { IMapTender } from '../hooks/useMapTenders';
import { formatArea } from '../utils/format';
import { glyphSvg } from '../utils/glyphs';
import { el, row } from './objectPopup';
import mapStyles from './ObjectsMap.module.css';
import styles from './TenderLayer.module.css';

const clean = (value?: string | null): string => value?.trim() ?? '';

/** Мини-карточка тендера для попапа маркера. Все строки данных — только через textContent. */
export const buildTenderPopup = ({ tender, won }: IMapTender): HTMLElement => {
  const root = el('div', mapStyles.popup);

  const head = el('div', mapStyles.popupHead);
  const tile = el('span', `${styles.tile} ${won ? styles.tileWon : styles.tileTender}`);
  tile.innerHTML = glyphSvg('tender', 20);
  const caption = el('div', mapStyles.popupCaption);
  caption.append(el('span', mapStyles.popupKind, won ? 'Тендер — выиграли' : 'Тендер'));
  const statusName = clean(tender.status?.name);
  if (statusName) {
    const chip = el('span', `${styles.chip} ${won ? styles.chipWon : styles.chipTender}`);
    chip.append(el('i', styles.dot), el('span', styles.chipText, statusName));
    caption.append(chip);
  }
  head.append(tile, caption);
  root.append(head, el('div', mapStyles.popupName, tender.title));

  const client = clean(tender.client_name);
  if (client) root.append(row('briefcase', client));
  const number = clean(tender.tender_number);
  if (number) root.append(row('tender', `№ ${number}`));
  const submission = tender.submission_date ? dayjs(tender.submission_date) : null;
  if (submission?.isValid()) root.append(row('calendar', `Подача: ${submission.format('DD.MM.YYYY')}`));
  if (tender.area != null) root.append(el('div', mapStyles.popupArea, formatArea(tender.area)));
  const address = clean(tender.object_address);
  if (address) root.append(row('pin', address));
  return root;
};
