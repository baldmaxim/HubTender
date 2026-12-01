import { FC, MutableRefObject, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Button, Modal } from 'antd';
import { GuardContext, type IGuardContext, type IUnsavedField } from './hooks/useUnsavedGuard';
import styles from './qaQuestions.module.css';

interface IPending {
  run: () => void;
}

/** Корень «грязных» полей: модалка «не сохранено» и предупреждение при закрытии вкладки браузера. */
export const UnsavedGuardProvider: FC<{ children: ReactNode }> = ({ children }) => {
  const fields = useRef(new Map<string, MutableRefObject<IUnsavedField>>());
  const [pending, setPending] = useState<IPending | null>(null);
  const [saving, setSaving] = useState(false);

  const dirtyFields = useCallback(
    () => Array.from(fields.current.values()).filter((ref) => ref.current.dirty),
    [],
  );

  const register = useCallback((id: string, field: MutableRefObject<IUnsavedField>) => {
    fields.current.set(id, field);
    return () => {
      if (fields.current.get(id) === field) fields.current.delete(id);
    };
  }, []);

  const guard = useCallback(
    (proceed: () => void) => {
      if (dirtyFields().length === 0) proceed();
      else setPending({ run: proceed });
    },
    [dirtyFields],
  );

  useEffect(() => {
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (dirtyFields().length === 0) return;
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [dirtyFields]);

  const handleSave = async () => {
    if (!pending) return;
    setSaving(true);
    let ok = true;
    for (const ref of dirtyFields()) {
      if (!(await ref.current.save())) {
        ok = false;
        break;
      }
    }
    setSaving(false);
    if (ok) {
      const { run } = pending;
      setPending(null);
      run();
    }
  };

  const handleDiscard = () => {
    if (!pending) return;
    dirtyFields().forEach((ref) => ref.current.discard());
    const { run } = pending;
    setPending(null);
    run();
  };

  const titles = pending ? Array.from(new Set(dirtyFields().map((ref) => ref.current.title))) : [];
  const title = titles.length === 1 ? titles[0] : 'Изменения не сохранены';

  const value = useMemo<IGuardContext>(() => ({ register, guard }), [register, guard]);

  return (
    <GuardContext.Provider value={value}>
      {children}
      <Modal
        open={pending !== null}
        title={title}
        onCancel={() => (saving ? undefined : setPending(null))}
        maskClosable={false}
        destroyOnHidden
        rootClassName={styles.guardModal}
        footer={[
          <Button key="cancel" disabled={saving} onClick={() => setPending(null)}>
            Отмена
          </Button>,
          <Button key="discard" danger disabled={saving} onClick={handleDiscard}>
            Не сохранять
          </Button>,
          <Button key="save" type="primary" loading={saving} onClick={() => void handleSave()}>
            Сохранить
          </Button>,
        ]}
      >
        Есть несохранённые изменения. Сохранить их перед продолжением?
      </Modal>
    </GuardContext.Provider>
  );
};

