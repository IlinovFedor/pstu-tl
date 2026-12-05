// Кнопки (ui-rules.md, «Фирменные приёмы»): главная — заливка primary, вторичная — контур, тихая — только текст.
// У всех на hover фон hover и текст on-hover. Высота 32px (compact — 28px).
import { forwardRef, type ReactNode } from 'react';
import { Button as RacButton, type ButtonProps as RacButtonProps } from 'react-aria-components';
import { cx } from '@/lib/cx';

export type ButtonVariant = 'primary' | 'secondary' | 'quiet';

export type ButtonProps = Omit<RacButtonProps, 'className' | 'children'> & {
  variant?: ButtonVariant;
  compact?: boolean;
  icon?: ReactNode;
  className?: string;
  children?: ReactNode;
};

const base =
  'inline-flex items-center justify-center gap-1.5 rounded-sm px-3 text-base whitespace-nowrap select-none cursor-default ' +
  'transition-colors duration-150 outline-none data-[focus-visible]:outline-2 data-[focus-visible]:outline-focus ' +
  'data-[disabled]:opacity-40 data-[disabled]:pointer-events-none';

const variants: Record<ButtonVariant, string> = {
  primary: 'bg-primary text-on-primary font-medium data-[hovered]:bg-hover data-[hovered]:text-on-hover data-[pressed]:bg-hover data-[pressed]:text-on-hover',
  secondary:
    'border border-border text-text data-[hovered]:bg-hover data-[hovered]:text-on-hover data-[hovered]:border-hover data-[pressed]:bg-hover data-[pressed]:text-on-hover',
  quiet: 'text-text data-[hovered]:bg-hover data-[hovered]:text-on-hover data-[pressed]:bg-hover data-[pressed]:text-on-hover',
};

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = 'secondary', compact, icon, className, children, ...rest },
  ref,
) {
  return (
    <RacButton ref={ref} {...rest} className={cx(base, variants[variant], compact ? 'h-7 px-2' : 'h-8', className)}>
      {icon}
      {children}
    </RacButton>
  );
});

/** Кнопка-иконка 32×32 (28×28 compact). Подпись обязательна: она и aria-label, и подсказка */
export const IconButton = forwardRef<HTMLButtonElement, Omit<ButtonProps, 'children' | 'icon'> & { label: string; children: ReactNode }>(
  function IconButton({ label, children, compact, variant = 'quiet', className, ...rest }, ref) {
    return (
      <RacButton
        ref={ref}
        aria-label={label}
        {...rest}
        className={cx(base, variants[variant], compact ? 'h-7 w-7 px-0' : 'h-8 w-8 px-0', className)}
      >
        <span title={label} className="inline-flex">
          {children}
        </span>
      </RacButton>
    );
  },
);
