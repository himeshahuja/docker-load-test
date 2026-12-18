import type { ButtonHTMLAttributes } from 'react';

export function Button({ variant = 'primary', ...props }:
  ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary' | 'secondary' | 'spark' }) {
  return <button className={`btn btn--${variant}`} {...props} />;
}
