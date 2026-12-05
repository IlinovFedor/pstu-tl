import { createFileRoute } from '@tanstack/react-router';
import { DisciplinesPage } from '@/features/disciplines/DisciplinesPage';

export type DisciplinesSearch = {
  /** поиск по названию дисциплины */
  q?: string;
  /** фильтр списка: нераспределённые, с ошибками */
  incomplete?: boolean;
  errors?: boolean;
  /** активная запись (открыта в панели) */
  record?: string;
  /** текстовый фильтр записей по группе, виду и преподавателю */
  rq?: string;
};

export const Route = createFileRoute('/years/$yearId/disciplines/{-$disciplineId}')({
  validateSearch: (s: Record<string, unknown>): DisciplinesSearch => ({
    q: typeof s.q === 'string' && s.q ? s.q : undefined,
    incomplete: s.incomplete === true || s.incomplete === 'true' ? true : undefined,
    errors: s.errors === true || s.errors === 'true' ? true : undefined,
    record: typeof s.record === 'string' ? s.record : undefined,
    rq: typeof s.rq === 'string' && s.rq ? s.rq : undefined,
  }),
  component: DisciplinesPage,
});
