import { useCallback, useEffect, useRef, useState } from 'react';
import { ensureKpShareLinks, getKpErrorInfo, listKpFiles } from '../../../../../lib/api/tenderKp';
import type { ITenderKpList } from '../../../../../lib/api/tenderKp';
import type { KpLinkMap } from '../kpLinks';

export interface ITenderKpFiles {
  data: ITenderKpList | null;
  loading: boolean;
  error: string | null;
  reload: () => Promise<void>;
  /** Постоянные ссылки файлов; грузятся после списка, список их не ждёт. */
  links: KpLinkMap;
  linksLoading: boolean;
  linksError: string | null;
  /** Перечитать ссылки; dropFileId — забыть прежний url файла (его отозвали). */
  reloadLinks: (dropFileId?: string) => Promise<void>;
}

const NO_LINKS: KpLinkMap = new Map();

/** Список КП тендера и постоянные ссылки; number === null — не грузить (вкладка не открыта). */
export const useTenderKpFiles = (number: string | null): ITenderKpFiles => {
  const [data, setData] = useState<ITenderKpList | null>(null);
  const [loading, setLoading] = useState(number !== null);
  const [error, setError] = useState<string | null>(null);
  const seqRef = useRef(0);
  const [links, setLinks] = useState<KpLinkMap>(NO_LINKS);
  const [linksLoading, setLinksLoading] = useState(false);
  const [linksError, setLinksError] = useState<string | null>(null);
  const linksSeqRef = useRef(0);

  const resetLinks = useCallback(() => {
    linksSeqRef.current += 1;
    setLinks(NO_LINKS);
    setLinksLoading(false);
    setLinksError(null);
  }, []);

  const reloadLinks = useCallback(
    async (dropFileId?: string) => {
      if (number === null) return;
      const seq = ++linksSeqRef.current;
      if (dropFileId !== undefined) {
        setLinks((prev) => new Map([...prev].filter(([id]) => id !== dropFileId)));
      }
      setLinksLoading(true);
      setLinksError(null);
      try {
        const next = await ensureKpShareLinks(number);
        if (seq !== linksSeqRef.current) return;
        setLinks(new Map(next.map((l) => [l.file_id, l.url])));
      } catch (err) {
        if (seq !== linksSeqRef.current) return;
        setLinksError(getKpErrorInfo(err).message);
      } finally {
        if (seq === linksSeqRef.current) setLinksLoading(false);
      }
    },
    [number],
  );

  const run = useCallback(
    async (silent: boolean) => {
      const seq = ++seqRef.current;
      if (number === null) {
        setData(null);
        setLoading(false);
        return;
      }
      if (!silent) setLoading(true);
      try {
        const next = await listKpFiles(number);
        if (seq !== seqRef.current) return;
        setData(next);
        setError(null);
        if (next.files.length > 0) void reloadLinks();
        else resetLinks();
      } catch (err) {
        if (seq !== seqRef.current) return;
        setError(getKpErrorInfo(err).message);
      } finally {
        if (seq === seqRef.current) setLoading(false);
      }
    },
    [number, reloadLinks, resetLinks],
  );

  useEffect(() => {
    setData(null);
    setError(null);
    resetLinks();
    void run(false);
    return () => {
      seqRef.current += 1;
      linksSeqRef.current += 1;
    };
  }, [run, resetLinks]);

  const reload = useCallback(() => run(true), [run]);
  return { data, loading, error, reload, links, linksLoading, linksError, reloadLinks };
};
