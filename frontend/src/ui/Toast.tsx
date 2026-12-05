// Тосты для фоновых операций: ошибка (из api/errors.ts) или короткое сообщение «Без изменений».
// Тоста «Отменить» нет: откат делается из журнала.
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import { X } from 'lucide-react';
import { describeError } from '@/api/errors';
import { cx } from '@/lib/cx';
import { Details } from './DataState';
import { Icon } from './Icon';

type ToastItem = { id: number; text: string; detail: string | null; tone: 'info' | 'error' };
type ToastApi = { info: (text: string) => void; error: (e: unknown, prefix?: string) => void };

const Ctx = createContext<ToastApi | null>(null);
let seq = 0;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const remove = useCallback((id: number) => setItems((xs) => xs.filter((x) => x.id !== id)), []);
  const push = useCallback(
    (t: Omit<ToastItem, 'id'>) => {
      const id = ++seq;
      setItems((xs) => [...xs.slice(-3), { ...t, id }]);
      setTimeout(() => remove(id), t.tone === 'error' ? 10000 : 4000);
    },
    [remove],
  );
  const [api] = useState<ToastApi>(() => ({
    info: (text) => push({ text, detail: null, tone: 'info' }),
    error: (e, prefix) => {
      const { text, detail } = describeError(e);
      push({ text: prefix ? `${prefix}: ${text}` : text, detail, tone: 'error' });
    },
  }));
  return (
    <Ctx.Provider value={api}>
      {children}
      <div className="fixed right-3 bottom-3 z-60 flex w-96 flex-col gap-2" aria-live="polite">
        {items.map((t) => (
          <div
            key={t.id}
            role={t.tone === 'error' ? 'alert' : 'status'}
            className={cx('flex items-start gap-2 rounded-sm border bg-bg px-3 py-2', t.tone === 'error' ? 'border-warn border-l-4' : 'border-border')}
          >
            <div className="min-w-0 flex-1">
              <div>{t.text}</div>
              {t.detail && <Details text={t.detail} />}
            </div>
            <button type="button" aria-label="Закрыть" className="text-muted hover:text-text" onClick={() => remove(t.id)}>
              <Icon as={X} />
            </button>
          </div>
        ))}
      </div>
    </Ctx.Provider>
  );
}

export function useToast() {
  const c = useContext(Ctx);
  if (!c) throw new Error('useToast вне ToastProvider');
  return c;
}
