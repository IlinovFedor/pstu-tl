// Экран «Пользователи»: создание, правка, удаление, восстановление, история и пароли.
// GET-список — в queries/common.ts (usersQuery).
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import type { S, UserResponse } from '../types';
import { invalidateCatalog, keys } from './keys';

export type UserRequest = S<'UserRequest'>;
export type UserCreateRequest = S<'UserCreateRequest'>;
export type IssuedPassword = S<'IssuedPassword'>;

const byId = (userId: string) => ({ path: { userId } });

/** Имя и роль текущего пользователя видны в шапке, поэтому вместе со списком обновляем и его */
const invalidate = (qc: QueryClient) =>
  Promise.all([invalidateCatalog(qc, ['users']), qc.invalidateQueries({ queryKey: keys.me })]);

/** Кладёт ответ сервера во все списки, чтобы строка обновилась до перезагрузки */
function putUser(qc: QueryClient, user: UserResponse) {
  qc.setQueriesData<UserResponse[]>({ queryKey: ['users'] }, (list) =>
    Array.isArray(list) ? list.map((x) => (x.id === user.id ? user : x)) : list,
  );
}

export function useCreateUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: UserCreateRequest) => unwrap(api.POST('/users', { body })),
    onSuccess: (user) => {
      qc.setQueryData<UserResponse[]>(keys.users({ showDeleted: true }), (list) => list && [...list, user]);
      return invalidate(qc);
    },
  });
}

/**
 * Правка пользователя. Он отправляется целиком, поэтому сохранения идут по очереди (scope),
 * и `build` собирает тело из последнего ответа сервера — соседняя правка не затирается.
 */
export function useUpdateUser(userId: string) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: `user-${userId}` },
    mutationFn: async (build: (current: UserResponse) => UserRequest) => {
      const current = qc.getQueryData<UserResponse[]>(keys.users({ showDeleted: true }))?.find((x) => x.id === userId);
      if (!current) throw new Error('пользователь не загружен');
      const res = await unwrap(api.PUT('/users/{userId}', { params: byId(userId), body: build(current) }));
      putUser(qc, res);
      return res;
    },
    onSuccess: () => invalidate(qc),
  });
}

export function useToggleUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, deletedAt }: UserResponse) => {
      if (deletedAt) await unwrap(api.POST('/users/{userId}/restore', { params: byId(id) }));
      else await unwrap(api.DELETE('/users/{userId}', { params: byId(id) }));
    },
    onSuccess: () => invalidate(qc),
  });
}

export function useUserHistory(userId: string | null) {
  return useQuery({
    queryKey: ['users', 'history', userId],
    queryFn: () => unwrap(api.GET('/users/{userId}/history', { params: byId(userId!) })),
    enabled: !!userId,
  });
}

/** Временные пароли живут только в ответе: в кэш запросов они не кладутся (gcTime: 0) */
export function useResetPasswords() {
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: (userIds: string[]) => unwrap(api.POST('/users/reset-passwords', { body: { userIds } })),
    // выдача - операция passwordChange без изменённых полей: в списке меняется только hasPassword
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] }),
  });
}

export function useChangePassword(userId: string) {
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: (newPassword: string) =>
      unwrap(api.POST('/users/{userId}/change-password', { params: byId(userId), body: { newPassword } })),
    onSuccess: (user) => {
      putUser(qc, user);
      return qc.invalidateQueries({ queryKey: ['users'] });
    },
  });
}
