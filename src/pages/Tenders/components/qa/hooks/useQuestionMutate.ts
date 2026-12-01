import { useCallback } from 'react';
import { App } from 'antd';
import { getQaConflict, getQaErrorInfo } from '../../../../../lib/api/tenderQa';
import type { IQaQuestionItem } from '../../../../../lib/api/tenderQa.types';
import { QA_CONFLICT_MESSAGE } from '../qaFormat';

/**
 * Общий каркас мутации вопроса: успех → refresh; 409 QA_CONFLICT → актуальная версия
 * (refresh) и «Ваш вариант» (onMine); прочие ошибки — сообщением. Возвращает успех.
 */
export const useQuestionMutate = (refresh: () => Promise<void>, onMine?: (text: string) => void) => {
  const { message } = App.useApp();
  return useCallback(
    async (run: () => Promise<unknown>, mineText?: string): Promise<boolean> => {
      try {
        await run();
        await refresh();
        return true;
      } catch (err) {
        if (getQaConflict<IQaQuestionItem>(err)) {
          message.warning(QA_CONFLICT_MESSAGE);
          if (mineText) onMine?.(mineText);
          await refresh();
        } else {
          message.error(getQaErrorInfo(err).message);
        }
        return false;
      }
    },
    [message, onMine, refresh],
  );
};
