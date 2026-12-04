// Экран «Справочники»: создание, правка, удаление, восстановление и история семи справочников.
// GET-списки — в queries/common.ts (useCatalog).
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import type { LogEntry, S } from '../types';
import type { CatalogItem } from './common';
import { invalidateCatalog, type CatalogKind } from './keys';

export type CatalogEntity = CatalogItem<CatalogKind>;

export type CatalogRequest =
  | S<'FacultyRequest'>
  | S<'DepartmentRequest'>
  | S<'BuildingRequest'>
  | S<'ClassroomRequest'>
  | S<'SpecializationRequest'>
  | S<'GroupRequest'>
  | S<'DisciplineRequest'>;

const idParam: Record<CatalogKind, string> = {
  faculties: 'facultyId',
  departments: 'departmentId',
  buildings: 'buildingId',
  classrooms: 'classroomId',
  specializations: 'specializationId',
  groups: 'groupId',
  disciplines: 'disciplineId',
};

// Ручки семи справочников одинаковы по форме, различаются путь, имя параметра и тело. Типы берём по факультетам.
const listPath = (kind: CatalogKind) => `/${kind}` as '/faculties';
const itemPath = <S extends string>(kind: CatalogKind, suffix: S) =>
  `/${kind}/{${idParam[kind]}}${suffix}` as `/faculties/{facultyId}${S}`;
const byId = (kind: CatalogKind, id: string) => ({ path: { [idParam[kind]]: id } as { facultyId: string } });
const asBody = (b: CatalogRequest) => b as S<'FacultyRequest'>;

/** Имена справочников видны друг в друге (корпус в аудитории, факультет в группе), поэтому сбрасываем все */
const invalidate = (qc: QueryClient) => invalidateCatalog(qc, ['catalog']);

export function useCreateCatalog(kind: CatalogKind) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: CatalogRequest) =>
      (await unwrap(api.POST(listPath(kind), { body: asBody(body) }))) as CatalogEntity,
    onSuccess: (item) => {
      // новая строка должна найтись в списке сразу, до перезагрузки
      qc.setQueriesData<CatalogEntity[]>({ queryKey: ['catalog', kind] }, (list) =>
        Array.isArray(list) ? [...list.filter((x) => x.id !== item.id), item] : list,
      );
      return invalidate(qc);
    },
  });
}

/**
 * Правка объекта. Он отправляется целиком, поэтому сохранения идут по очереди (scope),
 * и `build` собирает тело из последнего ответа сервера — соседняя правка не затирается.
 */
export function useUpdateCatalog(kind: CatalogKind, id: string) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: `catalog-${id}` },
    mutationFn: async (build: (current: CatalogEntity) => CatalogRequest) => {
      const current = qc
        .getQueryData<CatalogEntity[]>(['catalog', kind, { showDeleted: true }])
        ?.find((x) => x.id === id);
      if (!current) throw new Error('объект не загружен');
      const res = (await unwrap(
        api.PUT(itemPath(kind, ''), { params: byId(kind, id), body: asBody(build(current)) }),
      )) as CatalogEntity;
      qc.setQueriesData<CatalogEntity[]>({ queryKey: ['catalog', kind] }, (list) =>
        Array.isArray(list) ? list.map((x) => (x.id === id ? res : x)) : list,
      );
      return res;
    },
    onSuccess: () => invalidate(qc),
  });
}

export function useToggleCatalog(kind: CatalogKind) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, deletedAt }: CatalogEntity) => {
      if (deletedAt) await unwrap(api.POST(itemPath(kind, '/restore'), { params: byId(kind, id) }));
      else await unwrap(api.DELETE(itemPath(kind, ''), { params: byId(kind, id) }));
    },
    onSuccess: () => invalidate(qc),
  });
}

export function useCatalogHistory(kind: CatalogKind, id: string | null) {
  return useQuery({
    queryKey: ['catalog', kind, 'history', id],
    queryFn: async () =>
      (await unwrap(api.GET(itemPath(kind, '/history'), { params: byId(kind, id!) }))) as LogEntry[],
    enabled: !!id,
  });
}
