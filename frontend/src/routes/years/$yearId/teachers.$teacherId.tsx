import { createFileRoute } from '@tanstack/react-router';
import { TeacherPage } from '@/features/teachers/TeacherPage';

export type TeacherSearch = {
  /** активная запись (открыта в панели) */
  record?: string;
  /** текстовый фильтр записей */
  rq?: string;
  /** поиск и фильтр ведомости: по ним листаются соседние преподаватели */
  q?: string;
  dev?: boolean;
};

export const Route = createFileRoute('/years/$yearId/teachers/$teacherId')({
  validateSearch: (s: Record<string, unknown>): TeacherSearch => ({
    record: typeof s.record === 'string' ? s.record : undefined,
    rq: typeof s.rq === 'string' && s.rq ? s.rq : undefined,
    q: typeof s.q === 'string' && s.q ? s.q : undefined,
    dev: s.dev === true || s.dev === 'true' ? true : undefined,
  }),
  component: TeacherPage,
});
