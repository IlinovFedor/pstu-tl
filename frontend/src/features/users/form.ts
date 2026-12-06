// Поля пользователя по описаниям UserBase и UserLogin. Должность и ставка — в составе года, не здесь.
import type { UserRequest } from '@/api/queries/users';
import type { UserResponse } from '@/api/types';

export type Draft = {
  name: string;
  login: string;
};

export type DraftKey = keyof Draft;

const loginPattern = /^[a-z0-9._-]+$/;
/** Ввод логина сервер обрезает и приводит к нижнему регистру */
export const normalizeLogin = (s: string) => s.trim().toLowerCase();
/** Имя сервер хранит без пробелов по краям, пробелы внутри схлопнуты (описание UserBase) */
export const normalizeName = (s: string) => s.trim().replace(/\s+/g, ' ');

export const draftOf = (u: UserResponse): Draft => ({ name: u.name, login: u.login });

export function draftErrors(d: Draft, loginRequired: boolean): Partial<Record<DraftKey, string>> {
  const errors: Partial<Record<DraftKey, string>> = {};
  const login = normalizeLogin(d.login);
  if (!normalizeName(d.name)) errors.name = 'Введите ФИО';
  if (!login && loginRequired) errors.login = 'Введите логин';
  else if (login && !loginPattern.test(login)) errors.login = 'Только латинские буквы, цифры, точка, «_» и «-»';
  return errors;
}

/** Тело запроса или null, пока заполнено не всё */
export function toRequest(d: Draft): UserRequest | null {
  if (Object.keys(draftErrors(d, true)).length) return null;
  return { name: normalizeName(d.name), login: normalizeLogin(d.login) };
}
