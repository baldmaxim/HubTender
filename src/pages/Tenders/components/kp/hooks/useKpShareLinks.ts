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

/** Ссылки файла КП; fileId === null — окно закрыто, ничего не грузим. */
export const useKpShareLinks = (number: string, fileId: string | null): IKpShareLinks => {
  const { message } = App.useApp();
  const [items, setItems] = useState<IKpShareLink[]>([]);
  const [loading, setLoading] = useState(false);
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<IKpShareCreated | null>(null);
  const seqRef = useRef(0);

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
        setCreated(await createKpShareLink(number, fileId, ttlDays));
        await load();
      } catch (err) {
        message.error(getKpErrorInfo(err).message);
      } finally {
        setCreating(false);
      }
    },
    [number, fileId, load, message],
  );

  const revoke = useCallback(
    async (linkId: string) => {
      if (fileId === null) return;
      try {
        await revokeKpShareLink(number, fileId, linkId);
        message.success('Ссылка отозвана');
        if (created?.id === linkId) setCreated(null);
        await load();
      } catch (err) {
        message.error(getKpErrorInfo(err).message);
      }
    },
    [number, fileId, created, load, message],
  );

  return { items, loading, creating, created, create, revoke };
};
