// Автосохранение (ui-rules.md, «Взаимодействие»): индикатор «Сохранение… → Сохранено → Не сохранено · Повторить».
import { useCallback, useRef, useState } from 'react';
import { describeError } from '@/api/errors';

export type SaveState = { status: 'idle' | 'saving' | 'saved' | 'error'; error: unknown; retry: (() => void) | null };

function run<T>(
  fn: () => Promise<T>,
  pending: { current: number },
  setState: (u: SaveState | ((s: SaveState) => SaveState)) => void,
): Promise<T> {
  pending.current += 1;
  setState({ status: 'saving', error: null, retry: null });
  const p = fn();
  p.then(
    () => {
      pending.current -= 1;
      if (pending.current === 0) setState((s) => (s.status === 'error' ? s : { status: 'saved', error: null, retry: null }));
    },
    (error: unknown) => {
      pending.current -= 1;
      setState({ status: 'error', error, retry: () => void run(fn, pending, setState).catch(() => {}) });
    },
  );
  return p;
}

/**
 * Счётчик сохранений панели. `track(fn)` запускает сохранение и следит за ним; при ошибке запоминает fn для «Повторить».
 * Возвращает промис, который отклоняется при ошибке — поле по нему оставляет введённое значение.
 */
export function useSaveStatus() {
  const [state, setState] = useState<SaveState>({ status: 'idle', error: null, retry: null });
  const pending = useRef(0);

  const track = useCallback(<T,>(fn: () => Promise<T>): Promise<T> => run(fn, pending, setState), []);

  const reset = useCallback(() => setState({ status: 'idle', error: null, retry: null }), []);
  return { state, track, reset };
}

export function SaveIndicator({ state }: { state: SaveState }) {
  if (state.status === 'idle') return null;
  if (state.status === 'saving') return <span className="text-sm text-muted" aria-live="polite">Сохранение…</span>;
  if (state.status === 'saved') return <span className="text-sm text-muted" aria-live="polite">Сохранено</span>;
  const { text, detail } = describeError(state.error);
  return (
    <span role="alert" className="flex items-center gap-1 text-sm" title={detail ?? text}>
      <span className="rounded-xs bg-warn px-1.5 text-on-warn">Не сохранено</span>
      <span className="max-w-64 truncate text-muted">{text}</span>
      {state.retry && (
        <button type="button" className="text-accent underline hover:text-text" onClick={state.retry}>
          Повторить
        </button>
      )}
    </span>
  );
}
