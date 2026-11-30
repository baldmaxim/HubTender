import { useMemo } from 'react';
import type { CSSProperties } from 'react';
import { theme } from 'antd';
import { getQaCssVars } from '../qaCssVars';

/** CSS-переменные --qa-* из токенов antd текущей темы (для корня раздела и порталов — Modal). */
export const useQaCssVars = (): CSSProperties => {
  const { token } = theme.useToken();
  return useMemo(() => getQaCssVars(token), [token]);
};
