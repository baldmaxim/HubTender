import { FC } from 'react';
import { safeHref } from './qaFormat';

interface IQaLinkProps {
  url: string | null | undefined;
  label?: string;
}

/** Ссылка только для http(s); иначе — текстом. */
export const QaLink: FC<IQaLinkProps> = ({ url, label }) => {
  const href = safeHref(url);
  if (!url) return null;
  const text = label ?? url;
  return href ? (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {text}
    </a>
  ) : (
    <span>{text}</span>
  );
};
