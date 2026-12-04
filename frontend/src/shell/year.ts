// Текущий год: из маршрута /years/:yearId/..., иначе последний использованный (localStorage), иначе самый поздний по name.
import { useParams } from '@tanstack/react-router';
import { useYears } from '@/api/queries/common';
import type { YearResponse } from '@/api/types';

const KEY = 'lastYearId';

export const lastYear = {
  get: () => localStorage.getItem(KEY),
  set: (id: string) => localStorage.setItem(KEY, id),
};

/** Год по умолчанию из списка живых лет */
export function pickDefaultYear(years: YearResponse[]): YearResponse | undefined {
  const live = years.filter((y) => !y.deletedAt);
  const last = lastYear.get();
  return live.find((y) => y.id === last) ?? [...live].sort((a, b) => b.name - a.name)[0];
}

/** id года для навигации шелла; undefined, пока годы не загрузились или их нет */
export function useCurrentYearId(): string | undefined {
  const params = useParams({ strict: false }) as { yearId?: string };
  const years = useYears();
  if (params.yearId) return params.yearId;
  return years.data ? pickDefaultYear(years.data)?.id : undefined;
}
