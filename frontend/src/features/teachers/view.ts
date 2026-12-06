// Ведомость: ставочные группы, порядок строк, фильтр и отклонение от нормы ставки.
import type { Job, S, YearTeacher } from '@/api/types';

export type Calculations = S<'Calculations'>;
/** Строка ведомости: строка состава года (должность и ставка этого года) и её калькуляция */
export type TeacherRow = YearTeacher & Calculations;

/** Ставочные группы из описаний summaryTier1..3 (по должности в году) */
export const tiers: { id: 'tier1' | 'tier2' | 'tier3'; label: string; jobs: Job[] }[] = [
  { id: 'tier1', label: 'Ассистенты и ст. преподаватели', jobs: ['assistant', 'seniorLecturer'] },
  { id: 'tier2', label: 'Доценты', jobs: ['associateProfessor'] },
  { id: 'tier3', label: 'Профессора, зав. кафедрой и деканы', jobs: ['professor', 'departmentHead', 'dean'] },
];

/** Все часы преподавателя за год: очники, аспиранты (доп. входит в них) и заочники */
export const totalHours = (c: Calculations) =>
  c.fullTimeHoursTerm1 +
  c.fullTimeHoursTerm2 +
  c.postgraduateHoursTerm1 +
  c.postgraduateHoursTerm2 +
  c.partTimeHoursTerm1 +
  c.partTimeHoursTerm2;

/** Часы очников и аспирантуры за год (доп. входит) */
export const fullAndPostgrad = (c: Calculations) =>
  c.fullTimeHoursTerm1 + c.fullTimeHoursTerm2 + c.postgraduateHoursTerm1 + c.postgraduateHoursTerm2;

/** «Заочники, ₽ в месяц» — начисленное за год, делённое на это число месяцев */
export const monthsPerYear = 10;

export type Deviation = 'over' | 'under' | null;

/** По описанию wageDiffHours: перегруз — больше допуска; недобор — меньше минус допуска при ненулевой доп. */
export function deviation(c: Calculations, tolerance: number | undefined): Deviation {
  if (tolerance === undefined) return null;
  if (c.wageDiffHours > tolerance) return 'over';
  if (c.wageDiffHours < -tolerance && c.extraHoursTerm1 + c.extraHoursTerm2 !== 0) return 'under';
  return null;
}

export const deviationHint = { over: 'перевести в доп.', under: 'перевести в осн.' } as const;

export type SheetFilter = { q: string; dev: boolean };

/** Строки ведомости по группам, внутри группы по ФИО; пустые группы не показываются */
export function groupTeachers(rows: TeacherRow[], f: SheetFilter, tolerance: number | undefined) {
  const q = f.q.trim().toLowerCase();
  const match = rows.filter((r) => (!q || r.user.name.toLowerCase().includes(q)) && (!f.dev || deviation(r, tolerance)));
  return tiers
    .map((t) => ({
      ...t,
      rows: match.filter((r) => t.jobs.includes(r.job)).sort((a, b) => a.user.name.localeCompare(b.user.name, 'ru')),
    }))
    .filter((g) => g.rows.length > 0);
}

/** Почему строка ведомости оформлена как удалённое: удалена из состава года или удалён сам пользователь */
export function goneLabel(r: YearTeacher): { label: string; title: string } | null {
  if (r.user.deletedAt) return { label: 'удалён', title: 'Пользователь удалён' };
  if (r.deletedAt) return { label: 'удалён из состава', title: 'Удалён из состава года, часы остались в записях' };
  return null;
}
