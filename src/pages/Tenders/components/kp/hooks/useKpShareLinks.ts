import { useCallback, useEffect, useRef, useState } from 'react';
import { App } from 'antd';
import {
  createKpShareLink,
  getKpErrorInfo,
  listKpShareLinks,
  revokeKpShareLink,
} from '../../../../../lib/api/tenderKp';
import type { IKpShareCreated, IKpShareLink, KpShareTtlDays } from '../../../../../lib/api/tenderKp';

export interface IKpShareLinks {
  items: IKpShareLink[];
  loading: boolean;
  creating: boolean;
  /** Только что созданная ссылка: url виден один раз, пока окно открыто. */
  created: IKpShareCreated | null;
  create: (ttlDays: KpShareTtlDays) => Promise<void>;
  revoke: (linkId: string) => Promise<void>;
}

/**
 * Ссылки файла КП; fileId === null — окно закрыто, ничего не грузим. onChanged — после создания
 * или отзыва вкладка перечитывает постоянные ссылки: вместо отозванной постоянной появится новая.
 */
export const useKpShareLinks = (
  number: string,
  fileId: string | null,
  onChanged: (revokedPermanent: boolean) => Promise<void>,
): IKpShareLinks => {
  const { message } = App.useApp();
  const [items, setItems] = useState<IKpShareLink[]>([]);
  const [loading, setLoading] = useState(false);
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<IKpShareCreated | null>(null);
  const seqRef = useRef(0);
  // Окно могли переключить на другой файл, пока шёл запрос: старый список тогда не грузим.
  const fileRef = useRef(fileId);
  fileRef.current = fileId;

  const load = useCallback(async () => {
    const seq = ++seqRef.current;
    if (fileId === null) return;
    setLoading(true);
    try {
      const next = await listKpShareLinks(number, fileId);
      if (seq === seqRef.current) setItems(next);
    } catch (err) {
      if (seq === seqRef.current) message.error(getKpErrorInfo(err).message);
    } finally {
      if (seq === seqRef.current) setLoading(false);
    }
  }, [number, fileId, message]);

  useEffect(() => {
    setItems([]);
    setCreated(null);
    if (fileId === null) {
      seqRef.current += 1;
      setLoading(false);
      return;
    }
    void load();
  }, [fileId, load]);

  const create = useCallback(
    async (ttlDays: KpShareTtlDays) => {
      if (fileId === null) return;
      setCreating(true);
      try {
        const link = await createKpShareLink(number, fileId, ttlDays);
        if (fileRef.current === fileId) setCreated(link);
        await onChanged(false);
        if (fileRef.current === fileId) await load();
      } catch (err) {
        message.error(getKpErrorInfo(err).message);
      } finally {
        setCreating(false);
      }
    },
    [number, fileId, load, message, onChanged],
  );

  const revoke = useCallback(
    async (linkId: string) => {
      if (fileId === null) return;
      // url есть только у постоянной: лишь при её отзыве вкладка забывает ссылку файла.
      const permanent = items.some((l) => l.id === linkId && l.url !== null);
      try {
        await revokeKpShareLink(number, fileId, linkId);
        message.success('Ссылка отозвана');
        if (created?.id === linkId) setCreated(null);
        if (fileRef.current === fileId) await load();
        await onChanged(permanent);
        if (fileRef.current === fileId) await load();
      } catch (err) {
        message.error(getKpErrorInfo(err).message);
      }
    },
    [number, fileId, items, created, load, message, onChanged],
  );

  return { items, loading, creating, created, create, revoke };
};
