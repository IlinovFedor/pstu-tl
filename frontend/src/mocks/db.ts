// Хранилище мока в памяти и производные поля по формулам из описаний схемы.
// Мок нужен для глаз: правдоподобно, но не эталон бизнес-логики.
import type { Job, LogChange, LogEntry, LogSet, LogSetKind, RecordResponse, S, UserResponse, YearTeacher } from '@/api/types';
import { groupTypeShort, studyFormOf } from '@/lib/labels';
import { newId } from './ids';
import { seed } from './seed';

export type Named = { id: string; name: string; deletedAt: string | null };
export type DbUser = UserResponse & { password: string | null };
/** Строка состава года */
export type DbYearTeacher = S<'YearTeacherData'> & { id: string };
export type DbRecord = S<'RecordData'> & { id: string; yearId: string };
export type DbGroup = S<'GroupData'> & { id: string };
export type DbClassroom = S<'ClassroomData'> & { id: string };

export type Db = {
  /** id пользователя, от имени которого идут операции мока */
  meId: string;
  users: DbUser[];
  faculties: Named[];
  departments: Named[];
  buildings: Named[];
  specializations: Named[];
  disciplines: Named[];
  classrooms: DbClassroom[];
  groups: DbGroup[];
  years: S<'YearResponse'>[];
  /** Составы всех годов */
  yearTeachers: DbYearTeacher[];
  records: DbRecord[];
  /** Операции от старых к новым */
  logSets: LogSet[];
  imports: S<'FileImportResponse'>[];
  exports: S<'FileExportResponse'>[];
  reports: S<'FileReportResponse'>[];
};

export const db: Db = seed();

export const clone = <T>(x: T): T => structuredClone(x);
export const nowIso = () => new Date().toISOString();

export function find<T extends { id: string }>(list: T[], id: string): T | undefined {
  return list.find((x) => x.id === id);
}

export function nameOf(list: Named[], id: string): string {
  return find(list, id)?.name ?? '?';
}

export function ref(list: Named[], id: string): S<'EntityRef'> {
  return { id, name: nameOf(list, id), deletedAt: find(list, id)?.deletedAt ?? null };
}

// ---------- группы ----------

export function groupDisplayName(g: S<'GroupData'>): string {
  const yy = String(g.yearOfEnrollment % 100).padStart(2, '0');
  if (g.groupType === 'postgraduate') {
    return `${nameOf(db.specializations, g.specializationId)} ${nameOf(db.departments, g.departmentId)} ${g.snr}-${yy}`;
  }
  return `${nameOf(db.faculties, g.facultyId)} ${nameOf(db.specializations, g.specializationId)}-${yy}-${g.sequenceNumber}${groupTypeShort[g.groupType]}`;
}

export function groupResponse(g: DbGroup): S<'GroupResponse'> {
  return { ...clone(g), displayName: groupDisplayName(g) } as S<'GroupResponse'>;
}

export function studyFormOfGroup(groupId: string): S<'StudyForm'> {
  const t = find(db.groups, groupId)?.groupType;
  return t ? studyFormOf(t) : 'partTime';
}

// ---------- пользователи ----------

/** Служебные пользователи (admin, system): их нет в списке пользователей и в составах годов */
export const isService = (u: { role: S<'UserRole'> }) => u.role !== 'user';

export function userResponse(u: DbUser): UserResponse {
  const { password: _password, ...rest } = u;
  return clone(rest);
}

export function userRef(id: string): S<'EntityRef'> {
  const u = find(db.users, id);
  return { id, name: u?.name ?? '?', deletedAt: u?.deletedAt ?? null };
}

// ---------- состав года ----------

export function staffRow(yearId: string, userId: string): DbYearTeacher | undefined {
  return db.yearTeachers.find((t) => t.yearId === yearId && t.userId === userId);
}

/** Преподаватель состава года (строка есть, удалённая тоже, и не диспетчер): только ему назначаются часы */
export function isTeacherIn(yearId: string, userId: string): boolean {
  const row = staffRow(yearId, userId);
  return !!row && row.job !== 'dispatcher';
}

/** Есть часы в записях года, включая удалённые записи */
export function hasHoursIn(yearId: string, userId: string): boolean {
  return db.records.some((r) => r.yearId === yearId && r.teachers.some((t) => t.teacherId === userId));
}

export function yearTeacherData(row: DbYearTeacher): S<'YearTeacherData'> {
  const { id: _id, ...data } = row;
  return clone(data);
}

export function yearTeacherResponse(row: DbYearTeacher): YearTeacher {
  return { ...clone(row), user: userRef(row.userId) };
}

// ---------- записи ----------

export function recordData(r: DbRecord): S<'RecordData'> {
  const { id: _id, yearId: _yearId, ...data } = r;
  return clone(data);
}

export function recordName(r: DbRecord): string {
  const groups = r.groups.map((id) => (find(db.groups, id) ? groupDisplayName(find(db.groups, id)!) : '?'));
  return `${nameOf(db.disciplines, r.disciplineId)}, ${groups.join(', ')}`;
}

export function recordResponse(r: DbRecord): RecordResponse {
  const year = find(db.years, r.yearId)!;
  const distributedHours = r.teachers.reduce((s, t) => s + t.hours, 0);
  const cl = r.classroomId ? find(db.classrooms, r.classroomId) : undefined;
  // порядок и правила - как в описании RecordIssue: ссылки на удалённое проверяются только у живой записи
  const issues: S<'RecordIssue'>[] = [];
  if (distributedHours > r.hours) issues.push('overDistributed');
  if (r.deletedAt) {
    if (r.teachers.length > 0) issues.push('deletedRecordWithDistribution');
  } else {
    if (find(db.disciplines, r.disciplineId)?.deletedAt) issues.push('deletedDiscipline');
    if (r.groups.some((id) => find(db.groups, id)?.deletedAt)) issues.push('deletedGroup');
    if (cl?.deletedAt) issues.push('deletedClassroom');
    if (r.teachers.some((t) => find(db.users, t.teacherId)?.deletedAt)) issues.push('deletedTeacher');
    if (r.teachers.some((t) => staffRow(r.yearId, t.teacherId)?.deletedAt)) issues.push('deletedYearTeacher');
  }
  return {
    id: r.id,
    yearId: r.yearId,
    term: r.term,
    discipline: ref(db.disciplines, r.disciplineId),
    groups: r.groups.map((id) => {
      const grp = find(db.groups, id)!;
      return { group: { id, name: groupDisplayName(grp), deletedAt: grp.deletedAt }, course: year.name - grp.yearOfEnrollment + 1 };
    }),
    subgroup: r.subgroup,
    students: r.students,
    recordType: r.recordType,
    hours: r.hours,
    stream: r.stream,
    classroom: cl ? { id: cl.id, name: cl.name, deletedAt: cl.deletedAt } : null,
    requirements: [...r.requirements],
    comment: r.comment,
    beforeWeek1: r.beforeWeek1,
    beforeWeek2: r.beforeWeek2,
    afterWeek1: r.afterWeek1,
    afterWeek2: r.afterWeek2,
    teachers: r.teachers.map((t) => ({ teacherId: t.teacherId, teacher: userRef(t.teacherId), hours: t.hours, isExtra: t.isExtra })),
    distributedHours,
    isComplete: distributedHours === r.hours,
    flagged: r.flagged,
    issues,
    deletedAt: r.deletedAt,
  };
}

/** Записи года в выборках: живые и удалённые с распределением; с showDeleted — все */
export function visibleRecords(yearId: string, pred: (r: DbRecord) => boolean, showDeleted = false): DbRecord[] {
  return db.records.filter((r) => r.yearId === yearId && pred(r) && (showDeleted || !r.deletedAt || r.teachers.length > 0));
}

// ---------- калькуляции ----------

function emptyCalc(): S<'Calculations'> {
  return {
    fullTimeHoursTerm1: 0,
    fullTimeHoursTerm2: 0,
    postgraduateHoursTerm1: 0,
    postgraduateHoursTerm2: 0,
    extraHoursTerm1: 0,
    extraHoursTerm2: 0,
    calculatedWage: 0,
    extraWage: 0,
    partTimeHoursTerm1: 0,
    partTimeHoursTerm2: 0,
    partTimeCostYearly: 0,
    wageDiffHours: 0,
  };
}

/** Ставочная группа по должности: 1 — ассистенты и ст. преп., 2 — доценты, 3 — профессора, зав. каф. и деканы */
export function tierOf(job: Job): 1 | 2 | 3 | null {
  if (job === 'assistant' || job === 'seniorLecturer') return 1;
  if (job === 'associateProfessor') return 2;
  if (job === 'professor' || job === 'departmentHead' || job === 'dean') return 3;
  return null;
}

/** Калькуляция преподавателя в году по формулам из описания Calculations: должность и ставка — из состава года */
export function calculations(yearId: string, teacherId: string): S<'Calculations'> {
  const year = find(db.years, yearId)!;
  const row = staffRow(yearId, teacherId);
  const c = emptyCalc();
  for (const r of db.records) {
    if (r.yearId !== yearId || r.deletedAt) continue;
    const form = r.groups[0] ? studyFormOfGroup(r.groups[0]) : 'fullTime';
    for (const t of r.teachers) {
      if (t.teacherId !== teacherId) continue;
      const term = r.term;
      if (form === 'partTime') {
        if (term === 1) c.partTimeHoursTerm1 += t.hours;
        else c.partTimeHoursTerm2 += t.hours;
        continue;
      }
      if (form === 'fullTime') {
        if (term === 1) c.fullTimeHoursTerm1 += t.hours;
        else c.fullTimeHoursTerm2 += t.hours;
      } else if (term === 1) c.postgraduateHoursTerm1 += t.hours;
      else c.postgraduateHoursTerm2 += t.hours;
      if (t.isExtra) {
        if (term === 1) c.extraHoursTerm1 += t.hours;
        else c.extraHoursTerm2 += t.hours;
      }
    }
  }
  const extra = c.extraHoursTerm1 + c.extraHoursTerm2;
  const main =
    c.fullTimeHoursTerm1 + c.fullTimeHoursTerm2 + c.postgraduateHoursTerm1 + c.postgraduateHoursTerm2 - extra;
  const norm = year.wageNormalHours;
  c.calculatedWage = round2(main / norm);
  c.extraWage = round2(extra / norm);
  const tier = row ? tierOf(row.job) : null;
  const rate = tier === 1 ? year.extHourlyWageTier1 : tier === 2 ? year.extHourlyWageTier2 : year.extHourlyWageTier3;
  c.partTimeCostYearly = (c.partTimeHoursTerm1 + c.partTimeHoursTerm2) * rate;
  c.wageDiffHours = Math.round(main - norm * (row?.wage ?? 0));
  return c;
}

/** Сумма калькуляций (итоговые строки ведомости) */
export function sumCalculations(list: S<'Calculations'>[]): S<'Calculations'> {
  const s = emptyCalc();
  for (const c of list) for (const k of Object.keys(s) as (keyof S<'Calculations'>)[]) s[k] += c[k];
  for (const k of ['calculatedWage', 'extraWage'] as const) s[k] = round2(s[k]);
  return s;
}

const round2 = (n: number) => Math.round(n * 100) / 100;

// ---------- журнал ----------

/** Изменение одной сущности для LogSet */
/** Изменение журнала; deletedAt ссылки - состояние после изменения (next) */
export function change<T extends LogChange['entityType']>(
  entityType: T,
  entity: { id: string; name: string },
  prev: unknown,
  next: unknown,
): LogChange {
  const deletedAt = (next as { deletedAt?: string | null } | null)?.deletedAt ?? null;
  return { entityType, entity: { ...entity, deletedAt }, prev: clone(prev), new: clone(next) } as LogChange;
}

/** Добавляет операцию в ленту от имени текущего пользователя */
export function addLogSet(
  kind: LogSetKind,
  yearId: string | null,
  changes: LogChange[],
  revertsLogSetId: string | null = null,
): LogSet {
  const ls: LogSet = { id: newId(), author: userRef(db.meId), kind, yearId, revertsLogSetId, changes };
  db.logSets.push(ls);
  return ls;
}

/** История сущности (`*LogEntry`) по ленте операций, от старых к новым */
export function historyOf(entityId: string): LogEntry[] {
  const out: LogEntry[] = [];
  for (const ls of db.logSets) {
    const { changes, ...summary } = ls;
    for (const c of changes) if (c.entity.id === entityId) out.push({ logSet: summary, ...c } as LogEntry);
  }
  return out;
}
