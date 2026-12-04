import { createFileRoute } from '@tanstack/react-router';
import { UsersPage } from '@/features/users/UsersPage';

export type UsersSearch = {
  /** выбранный пользователь */
  id?: string;
  q?: string;
  /** только преподаватели */
  teachers?: boolean;
  /** только без пароля */
  nopass?: boolean;
  /** показывать удалённых */
  deleted?: boolean;
  /** открыта форма создания */
  new?: boolean;
  /** открыта история выбранного */
  history?: boolean;
};

const flag = (v: unknown) => (v === true || v === 'true' ? true : undefined);
// ?q=201 роутер читает числом
const text = (v: unknown) => (typeof v === 'string' || typeof v === 'number' ? String(v) || undefined : undefined);

export const Route = createFileRoute('/users')({
  validateSearch: (s: Record<string, unknown>): UsersSearch => ({
    id: text(s.id),
    q: text(s.q),
    teachers: flag(s.teachers),
    nopass: flag(s.nopass),
    deleted: flag(s.deleted),
    new: flag(s.new),
    history: flag(s.history),
  }),
  component: UsersPage,
});
