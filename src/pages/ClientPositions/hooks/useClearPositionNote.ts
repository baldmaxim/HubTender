import { message, Modal } from 'antd';
import { updatePositionsNote } from '../../../lib/api/positions';
import { getErrorMessage } from '../../../utils/errors';

export const useClearPositionNote = (
  setLoading: (loading: boolean) => void,
  applyLocalNoteUpdate: (positionIds: string[], note: string) => void,
  currentTheme: string,
  readOnly?: boolean,
) => {
  // Очистка примечания ГП (лист и раздел): PATCH /positions/note с пустой строкой.
  const handleClearNote = (positionId: string, event: React.MouseEvent, selectedTenderId: string | null) => {
    event.stopPropagation();
    if (readOnly) {
      message.warning('Срок редактирования истёк');
      return;
    }

    Modal.confirm({
      title: 'Очистить примечание ГП?',
      content: 'Примечание ГП этой строки будет удалено.',
      okText: 'Очистить',
      cancelText: 'Отмена',
      okButtonProps: { danger: true },
      rootClassName: currentTheme === 'dark' ? 'dark-modal' : '',
      onOk: async () => {
        setLoading(true);
        try {
          await updatePositionsNote([positionId], '', selectedTenderId);
          applyLocalNoteUpdate([positionId], '');
          message.success('Примечание ГП очищено');
        } catch (error) {
          console.error('Ошибка очистки примечания:', error);
          message.error('Ошибка очистки примечания: ' + getErrorMessage(error));
        } finally {
          setLoading(false);
        }
      },
    });
  };

  return { handleClearNote };
};
