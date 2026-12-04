// Экран «Журнал»: лента операций года или справочников, одна операция и её откат.
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import type { S } from '../types';
import { keys } from './keys';

export type LogSetFeedItem = S<'LogSetFeedItem'>;

/** `yearId = null` — лента справочников */
export function useLogSets(yearId: string | null) {
  return useQuery({
    queryKey: keys.logSets(yearId),
    queryFn: () => unwrap(api.GET('/log-sets', { params: { query: yearId ? { yearId } : {} } })),
  });
}

export function useLogSet(yearId: string | null, logSetId: string | undefined) {
  return useQuery({
    queryKey: [...keys.logSets(yearId), logSetId],
    queryFn: logSetId
      ? () => unwrap(api.GET('/log-sets/{logSetId}', { params: { path: { logSetId } } }))
      : skipToken,
  });
}

export function useRevertLogSet() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (logSetId: string) =>
      unwrap(api.POST('/log-sets/{logSetId}/revert', { params: { path: { logSetId } } })),
    // откат затрагивает сущности любых доменов, поэтому обновляется всё, где они видны
    onSuccess: () =>
      Promise.all(['years', 'catalog', 'users', 'log-sets'].map((k) => qc.invalidateQueries({ queryKey: [k] }))),
  });
}
