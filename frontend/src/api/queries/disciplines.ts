// Экран «Дисциплины»: список дисциплин года и записи дисциплины.
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import { keys } from './keys';
import { seedRecords } from './records';

export function useYearDisciplines(yearId: string) {
  return useQuery({
    queryKey: keys.yearDisciplines(yearId),
    queryFn: () => unwrap(api.GET('/years/{yearId}/disciplines', { params: { path: { yearId } } })),
  });
}

export function useDisciplineRecords(yearId: string, disciplineId: string | undefined) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.disciplineRecords(yearId, disciplineId ?? ''),
    queryFn: async () => {
      const res = await unwrap(
        api.GET('/years/{yearId}/disciplines/{disciplineId}', {
          params: { path: { yearId, disciplineId: disciplineId! } },
        }),
      );
      seedRecords(qc, yearId, res.records);
      return res;
    },
    enabled: !!disciplineId,
    placeholderData: (prev) => (prev && prev.discipline.id === disciplineId ? prev : undefined),
  });
}
