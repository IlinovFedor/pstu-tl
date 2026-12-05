import { createFileRoute } from '@tanstack/react-router';
import { TeachersPage } from '@/features/teachers/TeachersPage';

export type TeachersSearch = {
  /** поиск по ФИО */
  q?: string;
  /** только с отклонением от ставки */
  dev?: boolean;
  /** активная строка */
  t?: string;
};

export const Route = createFileRoute('/years/$yearId/teachers/')({
  validateSearch: (s: Record<string, unknown>): TeachersSearch => ({
    q: typeof s.q === 'string' && s.q ? s.q : undefined,
    dev: s.dev === true || s.dev === 'true' ? true : undefined,
    t: typeof s.t === 'string' ? s.t : undefined,
  }),
  component: TeachersPage,
});
