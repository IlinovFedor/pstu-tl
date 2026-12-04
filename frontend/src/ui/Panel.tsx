// Панель с фирменной линией rule сверху и заголовком под ней (ui-rules.md, «Фирменные приёмы»).
// Тело прокручивается внутри панели; шапка и панель действий закреплены.
import type { ReactNode } from 'react';
import { cx } from '@/lib/cx';

export function Panel({
  title,
  meta,
  actions,
  toolbar,
  children,
  className,
  bodyClassName,
  accent,
  as: Tag = 'section',
  ...rest
}: {
  title?: ReactNode;
  /** Вторичный текст рядом с заголовком (muted) */
  meta?: ReactNode;
  /** Справа в шапке: индикатор сохранения, кнопки */
  actions?: ReactNode;
  /** Строка под шапкой: поиск, фильтры, массовые действия */
  toolbar?: ReactNode;
  children?: ReactNode;
  className?: string;
  bodyClassName?: string;
  /** Линия 2px accent вместо 1px rule — текущая секция */
  accent?: boolean;
  as?: 'section' | 'aside' | 'div';
  'aria-label'?: string;
}) {
  return (
    <Tag className={cx('flex min-h-0 min-w-0 flex-col', accent ? 'border-t-2 border-accent' : 'border-t border-rule', className)} {...rest}>
      {(title || actions) && (
        <header className="flex min-h-9 shrink-0 items-center gap-3 px-3 pt-2 pb-1">
          {title && <h2 className="truncate text-md font-bold">{title}</h2>}
          {meta && <div className="min-w-0 truncate text-base text-muted">{meta}</div>}
          {actions && <div className="ml-auto flex shrink-0 items-center gap-2">{actions}</div>}
        </header>
      )}
      {toolbar && <div className="flex shrink-0 flex-wrap items-center gap-2 px-3 pb-2">{toolbar}</div>}
      <div className={cx('min-h-0 flex-1', bodyClassName ?? 'scroll-y')}>{children}</div>
    </Tag>
  );
}

/** Заголовок секции внутри панели или страницы: линия rule и заголовок 16/20 */
export function Section({ title, actions, children, className }: { title: ReactNode; actions?: ReactNode; children?: ReactNode; className?: string }) {
  return (
    <section className={cx('border-t border-rule pt-2', className)}>
      <header className="mb-2 flex items-center gap-3">
        <h3 className="text-md font-bold">{title}</h3>
        {actions && <div className="ml-auto flex items-center gap-2">{actions}</div>}
      </header>
      {children}
    </section>
  );
}
