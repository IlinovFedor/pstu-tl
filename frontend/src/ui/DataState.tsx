// Состояния данных (ui-rules.md, «Взаимодействие»): скелет строк, пустое состояние, ошибка с «Повторить».
import { useState, type ReactNode } from 'react';
import { describeError } from '@/api/errors';
import { Button } from './Button';

/** Скелет строк таблицы — вместо спиннера на весь экран */
export function SkeletonRows({ rows = 8, height = 32 }: { rows?: number; height?: number }) {
  return (
    <div aria-busy="true" aria-label="Загрузка">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-center gap-3 border-b border-border px-3" style={{ height }}>
          <div className="h-3 rounded-xs bg-surface" style={{ width: `${30 + ((i * 37) % 50)}%` }} />
          <div className="ml-auto h-3 w-12 rounded-xs bg-surface" />
        </div>
      ))}
    </div>
  );
}

/** Пустое состояние: одна строка текста и действие, если оно есть */
export function EmptyState({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex items-center gap-3 px-3 py-3 text-muted">
      <span>{children}</span>
      {action}
    </div>
  );
}

/** Ошибка загрузки: текст, «Подробнее» и «Повторить» */
export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const { text, detail } = describeError(error);
  return (
    <div role="alert" className="flex flex-col items-start gap-2 px-3 py-3">
      <div className="flex items-center gap-3">
        <span>Не удалось загрузить. {text}</span>
        {onRetry && (
          <Button compact onPress={onRetry}>
            Повторить
          </Button>
        )}
      </div>
      {detail && <Details text={detail} />}
    </div>
  );
}

/** Раскрываемая строка «Подробнее» с message сервера */
export function Details({ text }: { text: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="text-sm text-muted">
      <button type="button" className="underline decoration-dotted hover:text-text" onClick={() => setOpen((x) => !x)} aria-expanded={open}>
        Подробнее
      </button>
      {open && <div className="mt-1 break-all">{text}</div>}
    </div>
  );
}

/** Сообщение об ошибке формы: текст из api/errors.ts и «Подробнее» */
export function FormError({ error }: { error: unknown }) {
  if (!error) return null;
  const { text, detail } = describeError(error);
  return (
    <div role="alert" className="flex flex-col gap-1 border-l-3 border-warn pl-2">
      <span>{text}</span>
      {detail && <Details text={detail} />}
    </div>
  );
}
