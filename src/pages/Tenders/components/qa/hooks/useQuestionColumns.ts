import { useCallback, useState } from 'react';

export type OptionalColumnKey = 'ref' | 'responsible' | 'sent' | 'answerDate' | 'package' | 'accounted';

export const OPTIONAL_COLUMNS: { key: OptionalColumnKey; label: string }[] = [
  { key: 'ref', label: 'Раздел, шифр, лист' },
  { key: 'responsible', label: 'Ответственный' },
  { key: 'sent', label: 'Отправлен' },
  { key: 'answerDate', label: 'Ответ получен' },
  { key: 'package', label: 'Пакет' },
  { key: 'accounted', label: 'Учтено' },
];

const STORAGE_KEY = 'tenderQa.questions.optionalColumns';
const KNOWN = new Set<string>(OPTIONAL_COLUMNS.map((c) => c.key));

const read = (): OptionalColumnKey[] => {
  try {
    const raw: unknown = JSON.parse(window.localStorage.getItem(STORAGE_KEY) ?? '[]');
    return Array.isArray(raw) ? raw.filter((k): k is OptionalColumnKey => typeof k === 'string' && KNOWN.has(k)) : [];
  } catch {
    return [];
  }
};

/** Необязательные колонки таблицы вопросов; выбор хранится в localStorage (по умолчанию все выключены). */
export const useQuestionColumns = (): [OptionalColumnKey[], (next: OptionalColumnKey[]) => void] => {
  const [visible, setVisible] = useState<OptionalColumnKey[]>(read);
  const update = useCallback((next: OptionalColumnKey[]) => {
    setVisible(next);
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
    } catch {
      // localStorage недоступен — выбор действует до перезагрузки
    }
  }, []);
  return [visible, update];
};
