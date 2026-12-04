import { useEffect, useMemo, useState } from 'react';
import { getKpErrorInfo, listKpFiles } from '../../../lib/api/tenderKp';
import { message } from 'antd';

export interface ITenderKpOption {
  value: string;
  /** Имя файла. */
  label: string;
  /** Раздел файла; '' — без раздела. */
  folder: string;
}

export interface ITenderKpOptions {
  options: ITenderKpOption[];
  loading: boolean;
}

/** Файлы КП тендера для выбора в строке БСМ; грузятся один раз на номер тендера. */
export const useTenderKpOptions = (tenderNumber: string | null): ITenderKpOptions => {
  const [options, setOptions] = useState<ITenderKpOption[]>([]);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setOptions([]);
    if (!tenderNumber) {
      setLoading(false);
      return undefined;
    }
    let cancelled = false;
    setLoading(true);
    listKpFiles(tenderNumber)
      .then((list) => {
        if (cancelled) return;
        setOptions(list.files.map((f) => ({ value: f.id, label: f.file_name, folder: f.folder })));
      })
      .catch((err: unknown) => {
        if (!cancelled) message.warning(`Не удалось загрузить список КП портала: ${getKpErrorInfo(err).message}`);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [tenderNumber]);

  return useMemo(() => ({ options, loading }), [options, loading]);
};
