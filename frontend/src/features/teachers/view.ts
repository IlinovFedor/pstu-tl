// Ведомость: ставочные группы, порядок строк, фильтр и отклонение от нормы ставки.
import type { S, UserResponse, UserRole } from '@/api/types';

export type Calculations = S<'Calculations'>;
export type TeacherRow = UserResponse & Calculations;

/** Ставочные группы из описаний summaryTier1..3; `rest` — должности вне них (декан) */
export const tiers: { id: 'tier1' | 'tier2' | 'tier3' | 'rest'; label: string; roles: UserRole[] }[] = [
  { id: 'tier1', label: 'Ассистенты и ст. преподаватели', roles: ['assistant', 'seniorLecturer'] },
  { id: 'tier2', label: 'Доценты', roles: ['associateProfessor'] },
  { id: 'tier3', label: 'Профессора и зав. кафедрой', roles: ['professor', 'departmentHead'] },
  { id: 'rest', label: 'Вне ставочных групп', roles: ['dean'] },
];

export type Deviation = 'over' | 'under' | null;

/** По описанию wageDiffHours: перегруз — больше допуска; недобор — меньше минус допуска при ненулевой доп. */
export function deviation(c: Calculations, tolerance: number | undefined): Deviation {
  if (tolerance === undefined) return null;
  if (c.wageDiffHours > tolerance) return 'over';
  if (c.wageDiffHours < -tolerance && c.extraHoursTerm1 + c.extraHoursTerm2 !== 0) return 'under';
  return null;
}

export const deviationHint = { over: 'перевести в доп.', under: 'вернуть доп. в основную' } as const;

export type SheetFilter = { q: string; dev: boolean };

/** Строки ведомости по группам, внутри группы по ФИО; пустые группы не показываются */
export function groupTeachers(rows: TeacherRow[], f: SheetFilter, tolerance: number | undefined) {
  const q = f.q.trim().toLowerCase();
  const match = rows.filter((r) => (!q || r.name.toLowerCase().includes(q)) && (!f.dev || deviation(r, tolerance)));
  return tiers
    .map((t) => ({
      ...t,
      rows: match.filter((r) => t.roles.includes(r.role)).sort((a, b) => a.name.localeCompare(b.name, 'ru')),
    }))
    .filter((g) => g.rows.length > 0);
}
