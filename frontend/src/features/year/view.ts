import type { YearParams } from '@/api/queries/year';
import type { YearResponse } from '@/api/types';

/** Параметры года с пояснениями из описания YearParams */
export const yearParams: { key: keyof YearParams; label: string; hint: string; short: string }[] = [
  { key: 'wageNormalHours', label: 'Норма часов на ставку', short: 'Норма, ч', hint: 'Часы на одну ставку' },
  {
    key: 'extHourlyWageTier1',
    label: 'Час заочников: ассистенты и ст. преп., ₽',
    short: 'Ассист., ₽/ч',
    hint: 'Стоимость 1 часа заочников для ассистентов и ст. преподавателей',
  },
  {
    key: 'extHourlyWageTier2',
    label: 'Час заочников: доценты, ₽',
    short: 'Доценты, ₽/ч',
    hint: 'Стоимость 1 часа заочников для доцентов',
  },
  {
    key: 'extHourlyWageTier3',
    label: 'Час заочников: профессора, ₽',
    short: 'Проф., ₽/ч',
    hint: 'Стоимость 1 часа заочников для профессоров',
  },
  { key: 'wageTolerance', label: 'Допуск отклонения, ч', short: 'Допуск, ч', hint: 'Какое отклонение по часам от ставки считается нормой' },
];

/** Живые годы, кроме указанного, от поздних к ранним */
export function otherYears(years: YearResponse[], yearId: string): YearResponse[] {
  return years.filter((y) => !y.deletedAt && y.id !== yearId).sort((a, b) => b.name - a.name);
}

/** Год по умолчанию для источника и сравнения: ближайший предыдущий по номеру */
export function previousYear(years: YearResponse[], yearId: string): string | null {
  const cur = years.find((y) => y.id === yearId);
  if (!cur) return null;
  return otherYears(years, yearId).find((y) => y.name < cur.name)?.id ?? null;
}
