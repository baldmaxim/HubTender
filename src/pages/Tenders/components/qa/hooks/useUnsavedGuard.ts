import { MutableRefObject, createContext, useContext, useEffect, useRef } from 'react';

/** Поле с несохранёнными изменениями: регистрируется в списке, чтобы уход с него не терял ввод. */
export interface IUnsavedField {
  dirty: boolean;
  /** Заголовок модалки, когда несохранено только это поле («Решение не сохранено»). */
  title: string;
  /** Сохранить; true — успех. */
  save: () => Promise<boolean>;
  /** Отбросить несохранённое. */
  discard: () => void;
}

export interface IGuardContext {
  register: (id: string, field: MutableRefObject<IUnsavedField>) => () => void;
  /** Выполнить proceed сразу, если несохранённого нет, иначе — после выбора пользователя в модалке. */
  guard: (proceed: () => void) => void;
}

const NOOP_CONTEXT: IGuardContext = { register: () => () => undefined, guard: (proceed) => proceed() };
export const GuardContext = createContext<IGuardContext>(NOOP_CONTEXT);

/** guard(proceed): выполнить действие, предварительно спросив про несохранённое. */
export const useUnsavedGuard = (): IGuardContext['guard'] => useContext(GuardContext).guard;

/** Регистрирует поле в охране; field можно создавать на каждом рендере. */
export const useUnsavedField = (id: string, field: IUnsavedField): void => {
  const { register } = useContext(GuardContext);
  const ref = useRef(field);
  useEffect(() => {
    ref.current = field;
  });
  useEffect(() => register(id, ref), [register, id]);
};
