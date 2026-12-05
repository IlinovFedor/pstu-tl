// Поля пользователя по описаниям UserBase, UserRole и UserLogin.
import type { UserRequest } from '@/api/queries/users';
import type { S, UserResponse, UserRole } from '@/api/types';
import { roleLabel, teacherRoles } from '@/lib/labels';

export type Draft = {
  name: string;
  login: string;
  role: UserRole | null;
  departmentId: string | null;
  wage: S<'TeacherWage'> | null;
};

export type DraftKey = keyof Draft;

export const wages: S<'TeacherWage'>[] = [0.25, 0.5, 1];

export const isTeacherRole = (role: UserRole | null) => !!role && teacherRoles.includes(role);
export const needsDepartment = (role: UserRole | null) => role !== 'admin' && role !== 'system';

/** Служебный пользователь «Система» только читается (описание UserRole) */
export const isReadOnlyUser = (u: { role: UserRole }) => u.role === 'system';

/** `admin` не назначается; у пользователя, который уже admin, роль можно оставить */
export const roleOptions = (current: UserRole | null) =>
  (['dispatcher', ...teacherRoles, ...(current === 'admin' ? ['admin' as const] : [])] as UserRole[]).map((id) => ({
    id,
    label: roleLabel[id],
  }));

const loginPattern = /^[a-z0-9._-]+$/;
/** Ввод логина сервер обрезает и приводит к нижнему регистру */
export const normalizeLogin = (s: string) => s.trim().toLowerCase();

export const draftOf = (u: UserResponse): Draft => ({
  name: u.name,
  login: u.login,
  role: u.role,
  departmentId: u.departmentId,
  wage: u.wage,
});

export function draftErrors(d: Draft, loginRequired: boolean): Partial<Record<DraftKey, string>> {
  const errors: Partial<Record<DraftKey, string>> = {};
  const login = normalizeLogin(d.login);
  if (!d.name.trim()) errors.name = 'Введите ФИО';
  if (!login && loginRequired) errors.login = 'Введите логин';
  else if (login && !loginPattern.test(login)) errors.login = 'Только латинские буквы, цифры, точка, «_» и «-»';
  if (!d.role) errors.role = 'Выберите роль';
  if (needsDepartment(d.role) && !d.departmentId) errors.departmentId = 'Выберите кафедру';
  if (isTeacherRole(d.role) && d.wage === null) errors.wage = 'Выберите ставку';
  return errors;
}

/** Тело запроса или null, пока заполнено не всё. Лишние для роли кафедра и ставка обнуляются */
export function toRequest(d: Draft): UserRequest | null {
  if (!d.role || Object.keys(draftErrors(d, true)).length) return null;
  return {
    name: d.name.trim(),
    login: normalizeLogin(d.login),
    role: d.role,
    departmentId: needsDepartment(d.role) ? d.departmentId : null,
    wage: isTeacherRole(d.role) ? d.wage : null,
  };
}
