import { createFileRoute } from '@tanstack/react-router';
import { StaffPage } from '@/features/staff/StaffPage';

export type StaffSearch = {
  /** выбранный человек — id пользователя */
  id?: string;
  /** поиск по ФИО */
  q?: string;
  /** показывать удалённых из состава года */
  deleted?: boolean;
  /** открыта форма добавления */
  new?: boolean;
  /** открыта история выбранного */
  history?: boolean;
};

const flag = (v: unknown) => (v === true || v === 'true' ? true : undefined);
const text = (v: unknown) => (typeof v === 'string' || typeof v === 'number' ? String(v) || undefined : undefined);

export const Route = createFileRoute('/years/$yearId/staff')({
  validateSearch: (s: Record<string, unknown>): StaffSearch => ({
    id: text(s.id),
    q: text(s.q),
    deleted: flag(s.deleted),
    new: flag(s.new),
    history: flag(s.history),
  }),
  component: StaffPage,
});
