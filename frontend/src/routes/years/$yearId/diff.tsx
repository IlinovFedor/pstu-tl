import { createFileRoute } from '@tanstack/react-router';
import { DiffPage } from '@/features/year/DiffPage';
import { diffStatuses, type DiffStatus } from '@/features/year/diffView';

export type DiffSearch = {
  /** год, с которым сравниваем; без него — ближайший предыдущий */
  target?: string;
  /** поиск по дисциплине */
  q?: string;
  status?: DiffStatus;
  /** открытая строка: «disciplineId:term» */
  row?: string;
};

export const Route = createFileRoute('/years/$yearId/diff')({
  validateSearch: (s: Record<string, unknown>): DiffSearch => ({
    target: typeof s.target === 'string' ? s.target : undefined,
    q: typeof s.q === 'string' && s.q ? s.q : undefined,
    status: diffStatuses.find((x) => x === s.status),
    row: typeof s.row === 'string' ? s.row : undefined,
  }),
  component: DiffPage,
});
