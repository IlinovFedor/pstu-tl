import { createFileRoute } from '@tanstack/react-router';
import { YearsPage } from '@/features/year/YearsPage';

export type YearsSearch = {
  /** выбранный год */
  id?: string;
  q?: string;
  /** показывать удалённые */
  deleted?: boolean;
  /** открыта форма создания */
  new?: boolean;
  /** открыта история выбранного года */
  history?: boolean;
};

const flag = (v: unknown) => (v === true || v === 'true' ? true : undefined);

export const Route = createFileRoute('/years/')({
  validateSearch: (s: Record<string, unknown>): YearsSearch => ({
    id: typeof s.id === 'string' ? s.id : undefined,
    // ?q=2026 роутер читает числом
    q: typeof s.q === 'string' || typeof s.q === 'number' ? String(s.q) || undefined : undefined,
    deleted: flag(s.deleted),
    new: flag(s.new),
    history: flag(s.history),
  }),
  component: YearsPage,
});
