import type { CSSProperties } from 'react';
import type { GlobalToken } from 'antd';

/** Токены antd → CSS-переменные --qa-* для qa.module.css (динамические значения темы). */
export const getQaCssVars = (token: GlobalToken): CSSProperties =>
  ({
    '--qa-bg': token.colorBgContainer,
    '--qa-bg-elevated': token.colorBgElevated,
    '--qa-fill': token.colorFillQuaternary,
    '--qa-fill-strong': token.colorFillTertiary,
    '--qa-text': token.colorText,
    '--qa-muted': token.colorTextSecondary,
    '--qa-border': token.colorBorderSecondary,
    '--qa-accent': token.colorPrimary,
    '--qa-accent-bg': token.colorPrimaryBg,
    '--qa-danger': token.colorError,
    '--qa-success': token.colorSuccess,
    '--qa-radius': `${token.borderRadiusLG}px`,
  }) as CSSProperties;
