import { useEffect, useRef } from 'react';
import type { RefObject } from 'react';
import * as L from 'leaflet';
import { createTenderClusterIcon, createTenderMarker } from '../components/tenderMarkers';
import { buildTenderPopup } from '../components/tenderPopup';
import mapStyles from '../components/ObjectsMap.module.css';
import { createClusterGroup } from '../utils/clusterGroup';
import type { IMapTender } from './useMapTenders';

interface IUseTenderLayerParams {
  /** Карта создаётся эффектом ObjectsMap, объявленным выше вызова хука. */
  mapRef: RefObject<L.Map | null>;
  tenders: readonly IMapTender[];
  /** Точки слоя и ключ набора (для подгонки вида); вызывается при каждой перестройке маркеров. */
  onPointsChange: (points: L.LatLngTuple[], key: string) => void;
}

/** Слой тендеров: отдельная группа кластеров, не смешанная с объектами (у тех кольцо «в работе / построено»). */
export const useTenderLayer = ({ mapRef, tenders, onPointsChange }: IUseTenderLayerParams): void => {
  const clusterRef = useRef<L.MarkerClusterGroup | null>(null);

  useEffect(() => {
    const map = mapRef.current;
    if (!map) return undefined;
    const cluster = createClusterGroup({
      showCoverageOnHover: false,
      maxClusterRadius: 48,
      animate: !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
      iconCreateFunction: createTenderClusterIcon,
      spiderLegPolylineOptions: { className: mapStyles.spiderLeg, weight: 1.5 },
    });
    map.addLayer(cluster);
    clusterRef.current = cluster;
    return () => {
      cluster.remove();
      clusterRef.current = null;
    };
  }, [mapRef]);

  useEffect(() => {
    const cluster = clusterRef.current;
    if (!cluster) return;
    cluster.clearLayers();
    const points: L.LatLngTuple[] = [];
    const markers: L.Marker[] = [];
    for (const item of tenders) {
      const marker = createTenderMarker(item);
      marker.bindPopup(() => buildTenderPopup(item), {
        minWidth: 240,
        maxWidth: 300, // влезает в карту шириной 360 px
        autoPanPadding: [16, 16],
      });
      markers.push(marker);
      points.push([item.lat, item.lon]);
    }
    cluster.addLayers(markers);
    onPointsChange(points, tenders.map((item) => item.tender.id).join('|'));
  }, [tenders, onPointsChange]);
};
