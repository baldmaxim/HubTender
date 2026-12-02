import * as L from 'leaflet';
import { GLYPH_PATHS } from '../utils/glyphs';
import type { IMapTender } from '../hooks/useMapTenders';
import { PIN_VIEW_H, PIN_VIEW_W, buildPinHtml } from './markerIcons';
import mapStyles from './ObjectsMap.module.css';
import styles from './TenderLayer.module.css';

const PIN_WIDTH = 30;
/** Пины тендеров под пинами объектов: при совпадении координат объект остаётся сверху. */
const TENDER_Z_OFFSET = -500;

const createTenderPinIcon = (won: boolean): L.DivIcon => {
  const height = Math.round((PIN_WIDTH * PIN_VIEW_H) / PIN_VIEW_W);
  return L.divIcon({
    className: mapStyles.pinIcon,
    html: buildPinHtml(GLYPH_PATHS.tender, won ? styles.bodyWon : styles.bodyTender),
    iconSize: [PIN_WIDTH, height],
    iconAnchor: [PIN_WIDTH / 2, height],
    popupAnchor: [0, 4 - height],
  });
};

export const createTenderMarker = (item: IMapTender): L.Marker =>
  L.marker([item.lat, item.lon], {
    icon: createTenderPinIcon(item.won),
    title: item.tender.title,
    alt: item.tender.title,
    riseOnHover: true,
    zIndexOffset: TENDER_Z_OFFSET,
  });

/** Кластер тендеров: сплошное кольцо цвета тендеров, в центре число. */
export const createTenderClusterIcon = (cluster: L.MarkerCluster): L.DivIcon => {
  const total = cluster.getChildCount();
  const size = total < 10 ? 36 : total < 30 ? 42 : 48;
  return L.divIcon({
    className: styles.clusterIcon,
    html: `<div class="${styles.cluster}"><span class="${styles.clusterCount}">${total}</span></div>`,
    iconSize: [size, size],
  });
};
