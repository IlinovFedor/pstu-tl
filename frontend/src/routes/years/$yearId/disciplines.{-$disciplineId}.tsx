import { createFileRoute } from '@tanstack/react-router';
import { DisciplinesPage } from '@/features/disciplines/DisciplinesPage';

export type DisciplinesSearch = {
  /** поиск по названию дисциплины */
  q?: string;
  /** фильтры списка: нераспределённые, с ошибками, с удалёнными записями, с помеченными */
  incomplete?: boolean;
  errors?: boolean;
  withDeleted?: boolean;
  flagged?: boolean;
  /** «Показать удалённые»: дисциплины только с удалёнными записями и удалённые записи без распределения */
  deleted?: boolean;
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
    withDeleted: s.withDeleted === true || s.withDeleted === 'true' ? true : undefined,
    flagged: s.flagged === true || s.flagged === 'true' ? true : undefined,
    deleted: s.deleted === true || s.deleted === 'true' ? true : undefined,
    record: typeof s.record === 'string' ? s.record : undefined,
    rq: typeof s.rq === 'string' && s.rq ? s.rq : undefined,
  }),
  component: DisciplinesPage,
});
