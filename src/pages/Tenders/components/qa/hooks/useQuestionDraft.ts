import { useCallback, useState } from 'react';
import type { QaDirection } from '../../../../../lib/api/tenderQa.types';
import type { IQueuedFile } from '../qaFiles';

export interface IQuestionDraftValues {
  text: string;
  section: string;
  cipher: string;
  sheet: string;
  direction: QaDirection;
  responsibleId: string | null;
}

export interface IQuestionDraft {
  values: IQuestionDraftValues;
  setValue: <K extends keyof IQuestionDraftValues>(key: K, value: IQuestionDraftValues[K]) => void;
  queue: IQueuedFile[];
  setQueue: (next: IQueuedFile[]) => void;
  /** Введено ли что-то (текст или файлы) — для подтверждения отмены. */
  dirty: boolean;
  reset: () => void;
}

/** Состояние строки добавления вопроса. Живёт выше таблицы: смена страницы или раскладки его не стирает. */
export const useQuestionDraft = (defaultResponsibleId: string | null): IQuestionDraft => {
  const empty = useCallback(
    (): IQuestionDraftValues => ({
      text: '',
      section: '',
      cipher: '',
      sheet: '',
      direction: 'outgoing',
      responsibleId: defaultResponsibleId,
    }),
    [defaultResponsibleId],
  );
  const [values, setValues] = useState<IQuestionDraftValues>(empty);
  const [queue, setQueue] = useState<IQueuedFile[]>([]);

  const setValue = useCallback(
    <K extends keyof IQuestionDraftValues>(key: K, value: IQuestionDraftValues[K]) =>
      setValues((prev) => ({ ...prev, [key]: value })),
    [],
  );
  const reset = useCallback(() => {
    setValues(empty());
    setQueue([]);
  }, [empty]);

  return { values, setValue, queue, setQueue, dirty: values.text.trim() !== '' || queue.length > 0, reset };
};
