import { useCallback } from 'react';
import { App } from 'antd';
import { copyText } from '../../qa/qaFormat';
import { kpCopiedMessage } from '../kpLinks';
import type { IKpLinkBlock } from '../kpLinks';

export interface IKpCopy {
  copyUrl: (url: string) => void;
  copyBlock: (block: IKpLinkBlock) => void;
}

/**
 * Копирование ссылок. copyText вызывается синхронно по нажатию, без запросов перед ним:
 * иначе Safari запрещает запись в буфер.
 */
export const useKpCopy = (): IKpCopy => {
  const { message } = App.useApp();

  const copy = useCallback(
    (text: string, done: string) => {
      void copyText(text).then((ok) => {
        if (ok) message.success(done);
        else message.warning('Не удалось скопировать — выделите и скопируйте вручную');
      });
    },
    [message],
  );

  const copyUrl = useCallback((url: string) => copy(url, 'Ссылка скопирована'), [copy]);
  const copyBlock = useCallback(
    (block: IKpLinkBlock) => {
      if (block.count > 0) copy(block.text, kpCopiedMessage(block));
    },
    [copy],
  );

  return { copyUrl, copyBlock };
};
