// Размеры, которые пользователь меняет мышью: ширина списка дисциплин, высота панели записи.
// Хранятся в localStorage по ключу и переживают перезагрузку. Двойной клик по ручке возвращает размер по умолчанию.
import { useCallback, useState, type PointerEvent as ReactPointerEvent } from 'react';
import { cx } from '@/lib/cx';

const PREFIX = 'size:';

function read<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(PREFIX + key);
    return raw === null ? fallback : (JSON.parse(raw) as T);
  } catch {
    return fallback;
  }
}

function write(key: string, v: unknown) {
  if (v === undefined) localStorage.removeItem(PREFIX + key);
  else localStorage.setItem(PREFIX + key, JSON.stringify(v));
}

/** Один размер в px; undefined — размер по умолчанию */
export function useStoredSize(key: string): [number | undefined, (v: number | undefined) => void] {
  const [size, setSize] = useState<number | undefined>(() => read<number | undefined>(key, undefined));
  const set = useCallback(
    (v: number | undefined) => {
      setSize(v);
      write(key, v);
    },
    [key],
  );
  return [size, set];
}

/**
 * Ручка перетаскивания. `start()` отдаёт текущий размер в начале перетаскивания, `onResize` получает новый.
 * axis x — ширина (ручка у правого края), y — высота; `invert` — размер растёт при движении влево или вверх.
 */
export function ResizeHandle({
  axis,
  invert,
  min = 40,
  max = Infinity,
  start,
  onResize,
  onReset,
  label,
  className,
}: {
  axis: 'x' | 'y';
  invert?: boolean;
  min?: number;
  max?: number;
  start: () => number;
  onResize: (size: number) => void;
  onReset?: () => void;
  label: string;
  className?: string;
}) {
  const onPointerDown = (e: ReactPointerEvent<HTMLElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    const el = e.currentTarget;
    el.setPointerCapture(e.pointerId);
    const from = axis === 'x' ? e.clientX : e.clientY;
    const base = start();
    const move = (ev: PointerEvent) => {
      const d = (axis === 'x' ? ev.clientX : ev.clientY) - from;
      onResize(Math.round(Math.max(min, Math.min(max, base + (invert ? -d : d)))));
    };
    const up = () => {
      el.removeEventListener('pointermove', move);
      el.removeEventListener('pointerup', up);
      el.removeEventListener('pointercancel', up);
      document.body.style.removeProperty('cursor');
    };
    el.addEventListener('pointermove', move);
    el.addEventListener('pointerup', up);
    el.addEventListener('pointercancel', up);
    document.body.style.cursor = axis === 'x' ? 'col-resize' : 'row-resize';
  };

  return (
    <span
      role="separator"
      aria-orientation={axis === 'x' ? 'vertical' : 'horizontal'}
      aria-label={label}
      title={`${label}: потяните, двойной клик — по умолчанию`}
      onPointerDown={onPointerDown}
      onClick={(e) => e.stopPropagation()}
      onDoubleClick={(e) => {
        e.stopPropagation();
        onReset?.();
      }}
      className={cx(
        'absolute z-10 touch-none select-none hover:bg-rule',
        axis === 'x' ? 'inset-y-0 w-1.5 cursor-col-resize' : 'inset-x-0 h-1.5 cursor-row-resize',
        className,
      )}
    />
  );
}
