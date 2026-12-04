// Общие запросы фундамента: текущий пользователь, годы, списки справочников и преподавателей для комбобоксов.
// Мутации справочников, пользователей и годов живут в queries/<область>.ts агентов экранов.
import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import type { S } from '../types';
import { keys, type CatalogKind } from './keys';

export const meQuery = queryOptions({
  queryKey: keys.me,
  queryFn: () => unwrap(api.GET('/auth/me')),
  staleTime: Infinity,
  retry: false,
});

export function useMe() {
  return useQuery(meQuery);
}

export function useLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { login: string; password: string }) => unwrap(api.POST('/auth/login', { body })),
    onSuccess: (me) => {
      qc.clear();
      qc.setQueryData(keys.me, me);
    },
  });
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST('/auth/logout')),
    onSettled: () => qc.clear(),
  });
}

export const yearsQuery = (showDeleted = false) =>
  queryOptions({
    queryKey: keys.years(showDeleted),
    queryFn: () => unwrap(api.GET('/years', { params: { query: { showDeleted } } })),
  });

export function useYears(showDeleted = false) {
  return useQuery(yearsQuery(showDeleted));
}

const catalogPaths = {
  faculties: '/faculties',
  departments: '/departments',
  buildings: '/buildings',
  classrooms: '/classrooms',
  specializations: '/specializations',
  groups: '/groups',
  disciplines: '/disciplines',
} as const;

function fetchCatalog<K extends CatalogKind>(kind: K, showDeleted: boolean) {
  const path = catalogPaths[kind];
  // ручки списков справочников одинаковы по форме: GET с showDeleted
  return unwrap(api.GET(path as '/faculties', { params: { query: { showDeleted } } })) as Promise<CatalogItem<K>[]>;
}

type CatalogResponse = {
  faculties: S<'FacultyResponse'>;
  departments: S<'DepartmentResponse'>;
  buildings: S<'BuildingResponse'>;
  classrooms: S<'ClassroomResponse'>;
  specializations: S<'SpecializationResponse'>;
  groups: S<'GroupResponse'>;
  disciplines: S<'DisciplineResponse'>;
};
export type CatalogItem<K extends CatalogKind> = CatalogResponse[K];

export const catalogQuery = <K extends CatalogKind>(kind: K, showDeleted = false) =>
  queryOptions({
    queryKey: keys.catalog(kind, showDeleted),
    queryFn: () => fetchCatalog(kind, showDeleted),
    staleTime: 60_000,
  });

/** Список справочника. Для комбобоксов берите showDeleted=true: удалённые там видны и помечены */
export function useCatalog<K extends CatalogKind>(kind: K, showDeleted = false) {
  return useQuery(catalogQuery(kind, showDeleted));
}

export const usersQuery = (params: { teachersOnly?: boolean; hasPassword?: boolean; showDeleted?: boolean } = {}) =>
  queryOptions({
    queryKey: keys.users(params),
    queryFn: () => unwrap(api.GET('/users', { params: { query: params } })),
    staleTime: 60_000,
  });

/** Преподаватели (роль-должность), включая удалённых — для комбобоксов назначений */
export function useTeachers() {
  return useQuery(usersQuery({ teachersOnly: true, showDeleted: true }));
}
