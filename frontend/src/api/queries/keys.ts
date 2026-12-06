// Ключи кэша и инвалидация. Ключи — массивы с префиксом области.
import type { QueryClient } from '@tanstack/react-query';

export type CatalogKind =
  | 'faculties'
  | 'departments'
  | 'buildings'
  | 'classrooms'
  | 'specializations'
  | 'groups'
  | 'disciplines';

export const keys = {
  me: ['auth', 'me'] as const,
  years: (showDeleted = false) => ['years', 'list', { showDeleted }] as const,
  year: (yearId: string) => ['years', yearId] as const,
  yearDisciplines: (yearId: string, showDeleted = false) => ['years', yearId, 'disciplines', { showDeleted }] as const,
  disciplineRecords: (yearId: string, disciplineId: string, showDeleted = false) =>
    ['years', yearId, 'disciplines', disciplineId, { showDeleted }] as const,
  /** Последнее известное состояние записи; его читают автосохранения, чтобы не затереть соседнюю правку */
  record: (yearId: string, recordId: string) => ['years', yearId, 'records', recordId] as const,
  recordHistory: (yearId: string, recordId: string) => ['years', yearId, 'records', recordId, 'history'] as const,
  catalog: (kind: CatalogKind, showDeleted = false) => ['catalog', kind, { showDeleted }] as const,
  users: (params: { hasPassword?: boolean; showDeleted?: boolean } = {}) => ['users', params] as const,
  /** Состав года; строки удалённых пользователей приходят всегда, удалённые из состава — с showDeleted */
  yearStaff: (yearId: string, showDeleted = false) => ['years', yearId, 'staff', { showDeleted }] as const,
  yearStaffHistory: (yearId: string, userId: string) => ['years', yearId, 'staff', userId, 'history'] as const,
  logSets: (yearId: string | null) => ['log-sets', yearId ?? 'catalog'] as const,
};

/** После любой мутации внутри года */
export function invalidateYear(qc: QueryClient, yearId: string) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: ['years', yearId] }),
    qc.invalidateQueries({ queryKey: ['log-sets', yearId] }),
  ]);
}

/** После мутации справочника (`['catalog', kind]`) или пользователя (`['users']`): имена видны и в годах */
export function invalidateCatalog(qc: QueryClient, key: readonly unknown[]) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: key }),
    qc.invalidateQueries({ queryKey: ['years'] }),
    qc.invalidateQueries({ queryKey: ['log-sets', 'catalog'] }),
  ]);
}
