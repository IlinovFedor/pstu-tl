// Детерминированный сид мока: 2 года, 20 дисциплин, ~150 записей, 15 преподавателей и составы обоих лет,
// по 3–5 элементов справочников, десяток операций. В нём есть все статусы: недо- и перераспределение, удалённый
// пользователь и удалённый из состава года с часами, удалённая запись с часами, пометки, заочники, аспиранты,
// доп. нагрузка. Каждый назначенный в записи года есть в составе этого года. Опорные id — SEED в ids.ts.
import type { LogChange, LogSet, S } from '@/api/types';
import { groupTypeShort } from '@/lib/labels';
import type { Db, DbGroup, DbRecord, DbUser, DbYearTeacher, Named } from './db';
import { KIND, SEED, seedId, uuid7 } from './ids';

/** mulberry32 — один и тот же поток чисел при каждом запуске */
function rng(seedNum: number) {
  let a = seedNum;
  return () => {
    a |= 0;
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const named = (kind: number, names: string[], deleted: number[] = []): Named[] =>
  names.map((name, i) => ({
    id: seedId(kind, i + 1),
    name,
    deletedAt: deleted.includes(i + 1) ? '2026-10-14T09:12:00Z' : null,
  }));

const FACULTY = { etf: seedId(KIND.faculty, 1), fpmm: seedId(KIND.faculty, 2) };
const SPEC = {
  asu: seedId(KIND.specialization, 1),
  ivt: seedId(KIND.specialization, 2),
  ris: seedId(KIND.specialization, 3),
  pg: seedId(KIND.specialization, 4),
};
const DEP = { itas: seedId(KIND.department, 1), vt: seedId(KIND.department, 2) };

const G = {
  asu231: seedId(KIND.group, 1),
  asu232: seedId(KIND.group, 2),
  ivt241: seedId(KIND.group, 3),
  asu221z: seedId(KIND.group, 4),
  pg24: seedId(KIND.group, 5),
};

/** ФИО, логин, должность и ставка в текущем году */
const TEACHERS: [string, string, S<'Job'>, S<'TeacherWage'>][] = [
  ['Иванов И. И.', 'ivanov.ii', 'associateProfessor', 1],
  ['Петров П. П.', 'petrov.pp', 'seniorLecturer', 0.25],
  ['Сидорова А. В.', 'sidorova.av', 'assistant', 0.5],
  ['Кузнецов Д. С.', 'kuznetsov.ds', 'professor', 1],
  ['Смирнова Е. А.', 'smirnova.ea', 'associateProfessor', 1],
  ['Попов В. Н.', 'popov.vn', 'seniorLecturer', 1],
  ['Васильев А. А.', 'vasilev.aa', 'assistant', 0.5],
  ['Морозова Т. Г.', 'morozova.tg', 'associateProfessor', 0.5],
  ['Новиков С. Ю.', 'novikov.siu', 'departmentHead', 1],
  ['Фёдоров М. К.', 'fedorov.mk', 'seniorLecturer', 0.5],
  ['Волкова О. И.', 'volkova.oi', 'assistant', 0.25],
  ['Алексеев Р. Б.', 'alekseev.rb', 'associateProfessor', 1],
  ['Лебедева Н. П.', 'lebedeva.np', 'seniorLecturer', 0.5],
  ['Семёнов Г. Д.', 'semenov.gd', 'professor', 0.5],
  ['Егоров К. В.', 'egorov.kv', 'assistant', 0.25], // удалён, но с часами
];
const T = (n: number) => seedId(KIND.user, n); // n — номер в TEACHERS с 1
const DELETED_TEACHER = 15;
/** Удалена из состава текущего года, но часы в его записях остались */
const DELETED_YEAR_TEACHER = 13;
/** Должность и ставка в прошлом году, где они отличались от текущего */
const PREV_YEAR: Record<number, [S<'Job'>, S<'TeacherWage'>]> = {
  2: ['seniorLecturer', 0.5],
  3: ['assistant', 0.25],
  8: ['seniorLecturer', 0.5],
  11: ['assistant', 0.5],
};

const DISCIPLINES = [
  'Базы данных',
  'Информатика',
  'Программирование',
  'Алгоритмы и структуры данных',
  'Операционные системы',
  'Компьютерные сети',
  'Теория автоматического управления',
  'Моделирование систем',
  'Схемотехника',
  'Микропроцессорные системы',
  'Web-технологии',
  'Защита информации',
  'Математическая логика',
  'Дискретная математика',
  'Проектирование АСУ',
  'Интеллектуальные системы',
  'Архитектура ЭВМ',
  'Методы оптимизации',
  'Научно-исследовательская работа',
  'Технологии программирования', // удалена из справочника, записи остались
  'Компьютерная графика', // в году только удалённая запись без распределения
];

type RecTpl = {
  type: S<'RecordType'>;
  groups: string[];
  subgroup?: S<'Subgroup'>;
  students: number;
  hours: number;
  term: S<'Term'>;
};

const students: Record<string, number> = {
  [G.asu231]: 25,
  [G.asu232]: 24,
  [G.ivt241]: 22,
  [G.asu221z]: 13,
  [G.pg24]: 3,
};

/** Записи одной дисциплины по типовому плану: лекция на поток, практика, лабораторные по подгруппам, контроль */
function plan(groups: string[], term: S<'Term'>, opts: { ksr?: boolean; cw?: boolean; exam?: boolean; lab?: number }) {
  const out: RecTpl[] = [];
  const all = groups;
  const total = groups.reduce((s, g) => s + students[g], 0);
  out.push({ type: 'lecture', groups: all, students: total, hours: 36, term });
  for (const g of groups) {
    out.push({ type: 'practice', groups: [g], students: students[g], hours: 18, term });
    if (opts.lab) {
      const half = Math.ceil(students[g] / 2);
      out.push({ type: 'lab', groups: [g], subgroup: 1, students: half, hours: opts.lab, term });
      out.push({ type: 'lab', groups: [g], subgroup: 2, students: students[g] - half, hours: opts.lab, term });
    }
    if (opts.ksr) out.push({ type: 'ksr', groups: [g], students: students[g], hours: 4, term });
    if (opts.cw) out.push({ type: 'courseWork', groups: [g], students: students[g], hours: 3 * students[g], term });
    out.push({
      type: opts.exam ? 'exam' : 'pass',
      groups: [g],
      students: students[g],
      hours: opts.exam ? Math.round(students[g] * 0.35) : Math.round(students[g] * 0.25),
      term,
    });
  }
  return out;
}

export function seed(): Db {
  const rand = rng(20261204);
  const pick = <X,>(xs: X[]) => xs[Math.floor(rand() * xs.length)];

  const faculties = named(KIND.faculty, ['ЭТФ', 'ФПММ', 'ГНФ']);
  const departments = named(KIND.department, ['ИТАС', 'ВТ', 'ЭС']);
  const buildings = named(KIND.building, ['Главный корпус', 'Корпус А', 'Корпус Б', 'Корпус Г'], [4]);
  const specializations = named(KIND.specialization, ['АСУ', 'ИВТ', 'РИС', '09.06.01', 'КТЭИ']);
  const disciplines = named(KIND.discipline, DISCIPLINES, [20]);
  const classrooms = [
    ['А-201', 2],
    ['А-305', 2],
    ['Б-112', 3],
    ['Б-114', 3],
    ['Г-001', 1],
  ].map(([name, b], i) => ({
    id: seedId(KIND.classroom, i + 1),
    name: name as string,
    buildingId: seedId(KIND.building, b as number),
    deletedAt: null,
  }));

  const groups: DbGroup[] = [
    { id: G.asu231, facultyId: FACULTY.etf, specializationId: SPEC.asu, yearOfEnrollment: 2023, sequenceNumber: 1, groupType: 'bachelor', deletedAt: null },
    { id: G.asu232, facultyId: FACULTY.etf, specializationId: SPEC.asu, yearOfEnrollment: 2023, sequenceNumber: 2, groupType: 'bachelor', deletedAt: null },
    { id: G.ivt241, facultyId: FACULTY.etf, specializationId: SPEC.ivt, yearOfEnrollment: 2024, sequenceNumber: 1, groupType: 'bachelor', deletedAt: null },
    { id: G.asu221z, facultyId: FACULTY.etf, specializationId: SPEC.asu, yearOfEnrollment: 2022, sequenceNumber: 1, groupType: 'bachelorPartTime', deletedAt: null },
    { id: G.pg24, specializationId: SPEC.pg, departmentId: DEP.itas, snr: 'СНР-1', yearOfEnrollment: 2024, groupType: 'postgraduate', deletedAt: null },
    { id: seedId(KIND.group, 6), facultyId: FACULTY.fpmm, specializationId: SPEC.ris, yearOfEnrollment: 2021, sequenceNumber: 1, groupType: 'master', deletedAt: '2026-09-02T08:00:00Z' },
  ];

  const users: DbUser[] = TEACHERS.map(([name, login], i) => ({
    id: T(i + 1),
    name,
    login,
    role: 'user',
    deletedAt: i + 1 === DELETED_TEACHER ? '2026-10-01T07:30:00Z' : null,
    hasPassword: i % 5 !== 4,
    password: i % 5 !== 4 ? 'demo' : null,
  }));
  users.push(
    // был в составе только прошлого года: при добавлении должность и ставка берутся оттуда
    { id: SEED.teacherPrevOnly, name: 'Григорьев Л. М.', login: 'grigorev.lm', role: 'user', deletedAt: null, hasPassword: false, password: null },
    // ни в одном составе: при добавлении нужна должность
    { id: SEED.userNoStaff, name: 'Тихонова В. А.', login: 'tikhonova.va', role: 'user', deletedAt: null, hasPassword: false, password: null },
    { id: SEED.dispatcher, name: 'Орлова М. С.', login: 'orlova.ms', role: 'user', deletedAt: null, hasPassword: true, password: 'demo' },
    { id: seedId(KIND.user, 101), name: 'Администратор', login: 'admin', role: 'admin', deletedAt: null, hasPassword: true, password: 'demo' },
    // как в миграции 00010_users
    { id: '00000000-0000-7000-8000-000000000001', name: 'Система', login: 'system', role: 'system', deletedAt: null, hasPassword: false, password: null },
  );

  const params = { wageNormalHours: 300, extHourlyWageTier1: 310, extHourlyWageTier2: 420, extHourlyWageTier3: 560, wageTolerance: 20 };
  const years: S<'YearResponse'>[] = [
    { id: SEED.yearPrev, name: 2025, ...params, deletedAt: null },
    { id: SEED.year, name: 2026, ...params, deletedAt: null },
  ];

  // ---------- составы годов ----------
  let yn = 0;
  const yearTeachers: DbYearTeacher[] = [];
  const staff = (yearId: string, userId: string, job: S<'Job'>, wage: S<'TeacherWage'> | null, deletedAt: string | null = null) => {
    yn += 1;
    yearTeachers.push({ id: seedId(KIND.yearTeacher, yn), yearId, userId, job, wage, deletedAt });
  };
  TEACHERS.forEach(([, , job, wage], i) => {
    const [prevJob, prevWage] = PREV_YEAR[i + 1] ?? [job, wage];
    staff(SEED.yearPrev, T(i + 1), prevJob, prevWage);
  });
  staff(SEED.yearPrev, SEED.teacherPrevOnly, 'associateProfessor', 0.75);
  staff(SEED.yearPrev, SEED.dispatcher, 'dispatcher', null);
  TEACHERS.forEach(([, , job, wage], i) =>
    staff(SEED.year, T(i + 1), job, wage, i + 1 === DELETED_YEAR_TEACHER ? '2026-11-10T08:00:00Z' : null),
  );
  staff(SEED.year, SEED.dispatcher, 'dispatcher', null);

  // ---------- записи ----------
  const records: DbRecord[] = [];
  let rn = 0;
  const lecturers = [1, 4, 5, 8, 9, 12, 14]; // доценты, профессора, зав. каф.
  const juniors = [2, 3, 6, 7, 10, 11, 13];

  const add = (yearId: string, d: number, tpl: RecTpl, teachers: S<'TeacherHours'>[], extra: Partial<DbRecord> = {}) => {
    rn += 1;
    const w = tpl.hours >= 16 && ['lecture', 'practice', 'lab', 'ksr'].includes(tpl.type) ? 2 : 0;
    records.push({
      id: seedId(KIND.record, rn),
      yearId,
      term: tpl.term,
      disciplineId: seedId(KIND.discipline, d),
      groups: tpl.groups,
      subgroup: tpl.subgroup ?? 0,
      students: tpl.students,
      recordType: tpl.type,
      hours: tpl.hours,
      stream: tpl.type === 'lecture' && tpl.groups.length > 1 ? 1 : null,
      classroomId: tpl.type === 'lab' ? seedId(KIND.classroom, 3 + (rn % 2)) : tpl.type === 'lecture' ? seedId(KIND.classroom, 1) : null,
      requirements: tpl.type === 'lecture' ? ['multimedia'] : tpl.type === 'lab' ? ['markerBoard'] : [],
      comment: '',
      beforeWeek1: w,
      beforeWeek2: w,
      afterWeek1: w,
      afterWeek2: w === 0 ? 0 : 1,
      teachers,
      flagged: false,
      deletedAt: null,
      ...extra,
    });
  };
  const full = (id: number, hours: number, isExtra = false): S<'TeacherHours'>[] => [{ teacherId: T(id), hours, isExtra }];

  const disciplinePlans: { d: number; groups: string[]; term: S<'Term'>; opts: Parameters<typeof plan>[2] }[] = [
    { d: 1, groups: [G.asu231, G.asu232, G.ivt241], term: 1, opts: { ksr: true, cw: true, exam: true, lab: 16 } },
    { d: 2, groups: [G.ivt241], term: 1, opts: { exam: true, lab: 16 } },
    { d: 3, groups: [G.asu231, G.asu232], term: 1, opts: { lab: 32, exam: true } },
    { d: 4, groups: [G.asu231], term: 2, opts: { exam: true, lab: 16 } },
    { d: 5, groups: [G.asu232], term: 2, opts: { lab: 16 } },
    { d: 6, groups: [G.asu231, G.asu232], term: 2, opts: {} },
    { d: 7, groups: [G.asu231], term: 1, opts: { exam: true, cw: true } },
    { d: 8, groups: [G.asu232], term: 2, opts: { lab: 16 } },
    { d: 9, groups: [G.ivt241], term: 1, opts: { lab: 16, exam: true } },
    { d: 10, groups: [G.ivt241], term: 2, opts: { lab: 16 } },
    { d: 11, groups: [G.asu231], term: 2, opts: {} },
    { d: 12, groups: [G.asu232], term: 1, opts: { exam: true } },
    { d: 13, groups: [G.ivt241], term: 1, opts: {} },
    { d: 14, groups: [G.ivt241], term: 2, opts: { exam: true } },
    { d: 15, groups: [G.asu231], term: 2, opts: { cw: true } },
    { d: 16, groups: [G.asu232], term: 1, opts: { lab: 16 } },
    { d: 17, groups: [G.asu231], term: 1, opts: {} },
    { d: 18, groups: [G.asu232], term: 2, opts: { exam: true } },
    { d: 20, groups: [G.ivt241], term: 2, opts: {} },
  ];

  // распределённость по дисциплинам: complete / partial / none
  const state: Record<number, 'complete' | 'partial' | 'none'> = { 1: 'partial', 2: 'complete', 6: 'none', 11: 'partial', 15: 'none', 17: 'partial' };

  for (const p of disciplinePlans) {
    const lecturer = lecturers[p.d % lecturers.length];
    const junior = juniors[p.d % juniors.length];
    const st = state[p.d] ?? 'complete';
    plan(p.groups, p.term, p.opts).forEach((tpl, i) => {
      let teachers: S<'TeacherHours'>[] = [];
      const who = tpl.type === 'lecture' || tpl.type === 'exam' || tpl.type === 'courseWork' ? lecturer : junior;
      if (st === 'complete' || (st === 'partial' && (i % 3 !== 2 || tpl.type === 'lecture'))) teachers = full(who, tpl.hours);
      add(SEED.year, p.d, tpl, teachers);
    });
  }

  // «Базы данных»: две лабораторные делят двое, одна перераспределена, одна с доп. нагрузкой, одна помечена
  const big = records.filter((r) => r.disciplineId === SEED.disciplineBig);
  const labs = big.filter((r) => r.recordType === 'lab');
  labs[0].teachers = [
    { teacherId: T(2), hours: 8, isExtra: false },
    { teacherId: T(3), hours: 8, isExtra: false },
  ];
  labs[1].teachers = [{ teacherId: T(2), hours: 20, isExtra: false }];
  labs[2].teachers = [{ teacherId: T(2), hours: 16, isExtra: true }];
  labs[3].flagged = true;
  labs[3].comment = 'В УМУ указано 16 ч, по факту 12 — уточнить';
  // Петров перегружен (ставка 0,25): ещё практики
  big.filter((r) => r.recordType === 'practice').forEach((r) => (r.teachers = full(2, r.hours)));

  // удалённый преподаватель с часами — «Схемотехника»
  const sch = records.filter((r) => r.disciplineId === seedId(KIND.discipline, 9));
  sch[1].teachers = full(DELETED_TEACHER, sch[1].hours);
  // удалённая запись с распределением — «Компьютерные сети»
  const net = records.filter((r) => r.disciplineId === seedId(KIND.discipline, 6));
  net[1].teachers = full(6, net[1].hours);
  net[1].deletedAt = '2026-11-02T10:15:00Z';
  // и удалённая запись без распределения: видна по «Показать удалённые»
  add(SEED.year, 6, { type: 'practice', groups: [G.asu231], students: 25, hours: 16, term: 2 }, [], { deletedAt: '2026-11-02T10:15:00Z' });
  // дисциплина, выпавшая из плана: только удалённая запись без распределения
  add(SEED.year, 21, { type: 'lecture', groups: [G.ivt241], students: 22, hours: 18, term: 1 }, [], { deletedAt: '2026-11-02T10:15:00Z' });
  // пометки
  records.filter((r) => r.disciplineId === seedId(KIND.discipline, 12))[0].flagged = true;

  // заочники и аспиранты
  for (const [d, who] of [
    [1, 1],
    [3, 4],
    [9, 12],
  ] as const) {
    add(SEED.year, d, { type: 'lecture', groups: [G.asu221z], students: 13, hours: 8, term: 2 }, full(who, 8));
    add(SEED.year, d, { type: 'lab', groups: [G.asu221z], students: 13, hours: 8, term: 2 }, d === 9 ? [] : full(who, 8));
    add(SEED.year, d, { type: 'exam', groups: [G.asu221z], students: 13, hours: 5, term: 2 }, full(who, 5));
  }
  add(SEED.year, 19, { type: 'practice', groups: [G.pg24], students: 3, hours: 36, term: 1 }, full(4, 36));
  add(SEED.year, 19, { type: 'pass', groups: [G.pg24], students: 3, hours: 2, term: 1 }, full(4, 2));
  add(SEED.year, 16, { type: 'lecture', groups: [G.pg24], students: 3, hours: 18, term: 2 }, full(14, 18, true));
  add(SEED.year, 16, { type: 'thesis', groups: [G.pg24], students: 3, hours: 75, term: 2 }, [
    { teacherId: T(14), hours: 50, isExtra: false },
  ]);

  // прошлый год: часть дисциплин, всё распределено
  for (const p of disciplinePlans.slice(0, 9)) {
    const lecturer = lecturers[(p.d + 1) % lecturers.length];
    const junior = juniors[(p.d + 2) % juniors.length];
    plan(p.groups.slice(0, 1), p.term, { exam: p.opts.exam }).forEach((tpl) => {
      add(SEED.yearPrev, p.d, { ...tpl, hours: tpl.type === 'lecture' ? 34 : tpl.hours }, full(tpl.type === 'practice' ? junior : lecturer, tpl.type === 'lecture' ? 34 : tpl.hours));
    });
  }
  // запись прошлого года по дисциплине, которой нет в текущем
  add(SEED.yearPrev, 19, { type: 'lecture', groups: [G.asu231], students: 25, hours: 18, term: 1 }, full(5, 18));

  // ---------- файлы ----------
  const imports: S<'FileImportResponse'>[] = [
    { id: seedId(KIND.fileImport, 1), yearId: SEED.year, name: 'Кафедра_ИТАС_Шахматка_v1.xlsm', hash: 'a3f1c9', teacherHours: true, deletedAt: '2026-11-20T09:00:00Z' },
    { id: seedId(KIND.fileImport, 2), yearId: SEED.year, name: 'Кафедра_ИТАС_Шахматка_v2.xlsm', hash: '7be210', teacherHours: false, deletedAt: null },
    { id: seedId(KIND.fileImport, 3), yearId: SEED.year, name: 'Кафедра_ИТАС_Шахматка_черновик.xlsm', hash: '19c0de', teacherHours: false, deletedAt: '2026-11-03T12:00:00Z' },
  ];
  const exports: S<'FileExportResponse'>[] = [{ id: seedId(KIND.fileExport, 1), yearId: SEED.year, deletedAt: null }];
  const reports: S<'FileReportResponse'>[] = [
    { id: seedId(KIND.fileReport, 1), teacherId: T(1), deletedAt: null },
    { id: seedId(KIND.fileReport, 2), teacherId: T(2), deletedAt: null },
  ];

  const db: Db = {
    meId: SEED.dispatcher,
    users,
    faculties,
    departments,
    buildings,
    specializations,
    disciplines,
    classrooms,
    groups,
    years,
    yearTeachers,
    records,
    logSets: [],
    imports,
    exports,
    reports,
  };
  db.logSets = seedLogSets(db, pick);
  return db;
}

/** Десяток операций за ноябрь 2026: импорт, правки, массовая правка, удаление, откат, справочники */
function seedLogSets(db: Db, pick: <X>(xs: X[]) => X): LogSet[] {
  const out: LogSet[] = [];
  let t = Date.UTC(2026, 10, 2, 5, 40);
  const cur = db.records.filter((r) => r.yearId === SEED.year);
  const author = (id: string) => {
    const u = db.users.find((x) => x.id === id)!;
    return { id, name: u.name, deletedAt: u.deletedAt };
  };
  const data = (r: DbRecord): S<'RecordData'> => {
    const { id: _i, yearId: _y, ...d } = structuredClone(r);
    return d;
  };
  const nm = (list: Named[], id: string) => list.find((x) => x.id === id)?.name ?? '?';
  const groupName = (id: string) => {
    const g = db.groups.find((x) => x.id === id)!;
    const yy = String(g.yearOfEnrollment % 100).padStart(2, '0');
    return g.groupType === 'postgraduate'
      ? `${nm(db.specializations, g.specializationId)} ${nm(db.departments, g.departmentId)} ${g.snr}-${yy}`
      : `${nm(db.faculties, g.facultyId)} ${nm(db.specializations, g.specializationId)}-${yy}-${g.sequenceNumber}${groupTypeShort[g.groupType]}`;
  };
  const recName = (r: DbRecord) => [nm(db.disciplines, r.disciplineId), ...r.groups.map(groupName)].join(', ');
  const recChange = (r: DbRecord, prev: S<'RecordData'> | null, next = data(r)): LogChange => ({
    entityType: 'record',
    entity: { id: r.id, name: recName(r), deletedAt: next?.deletedAt ?? null },
    prev,
    new: next,
  });
  const yt = (userId: string) => db.yearTeachers.find((x) => x.yearId === SEED.year && x.userId === userId)!;
  const ytData = (row: DbYearTeacher): S<'YearTeacherData'> => {
    const { id: _yid, ...d } = structuredClone(row);
    return d;
  };
  const ytChange = (row: DbYearTeacher, prev: S<'YearTeacherData'> | null): LogChange => ({
    entityType: 'yearTeacher',
    entity: { id: row.id, name: author(row.userId).name, deletedAt: row.deletedAt },
    prev,
    new: ytData(row),
  });
  const push = (kind: S<'LogSetKind'>, yearId: string | null, changes: LogChange[], who = SEED.dispatcher, reverts: string | null = null) => {
    t += 1000 * 60 * (37 + out.length * 113);
    const ls: LogSet = { id: uuid7(t, out.length + 1), author: author(who), kind, yearId, revertsLogSetId: reverts, changes };
    out.push(ls);
    return ls;
  };

  // справочники, созданные импортом
  push('create', null, [
    { entityType: 'group', entity: { id: G.pg24, name: '09.06.01 ИТАС СНР-1-24', deletedAt: null }, prev: null, new: structuredClone(db.groups[4]) },
  ], seedId(KIND.user, 101));
  // импорт
  const imp = db.imports[0];
  push('import', SEED.year, [
    { entityType: 'fileImport', entity: { id: imp.id, name: imp.name, deletedAt: null }, prev: null, new: { name: imp.name, hash: imp.hash, teacherHours: imp.teacherHours, deletedAt: null } },
    // состав года из заголовков колонок преподавателей
    ...[1, 2, 3, 4].map((n) => ytChange(yt(T(n)), null)),
    ...cur.slice(0, 12).map((r) => recChange(r, null, { ...data(r), teachers: [], flagged: false })),
  ], seedId(KIND.user, 101));
  // массовое назначение
  const assigned = cur.filter((r) => r.disciplineId === SEED.disciplineComplete).slice(0, 5);
  const batch = push('batchEdit', SEED.year, assigned.map((r) => recChange(r, { ...data(r), teachers: [] })));
  // правки записей
  for (const r of [cur[3], cur[7], pick(cur)]) push('update', SEED.year, [recChange(r, { ...data(r), comment: 'старый комментарий', beforeWeek1: 0 })]);
  // удаление записи
  const del = db.records.find((r) => r.deletedAt && r.yearId === SEED.year)!;
  push('delete', SEED.year, [recChange(del, { ...data(del), deletedAt: null })]);
  // ошибочное массовое снятие и его откат
  const wrong = push('batchEdit', SEED.year, assigned.slice(0, 2).map((r) => recChange(r, data(r), { ...data(r), teachers: [] })), T(9));
  push('revert', SEED.year, assigned.slice(0, 2).map((r) => recChange(r, { ...data(r), teachers: [] }, data(r))), SEED.dispatcher, wrong.id);
  // справочник: переименование дисциплины
  const d = db.disciplines[10];
  push('update', null, [{ entityType: 'discipline', entity: { id: d.id, name: d.name, deletedAt: null }, prev: { name: 'Web-программирование', deletedAt: null }, new: { name: d.name, deletedAt: null } }]);
  // изменение пользователя: опечатка в ФИО
  const u = db.users[7];
  const { password: _p, hasPassword: _h, id: _id, ...ud } = u;
  push('update', null, [{ entityType: 'user', entity: { id: u.id, name: u.name, deletedAt: ud.deletedAt }, prev: { ...ud, name: 'Морозва Т. Г.' }, new: ud }]);
  // состав года: повышение в должности и удалённый из состава
  const promoted = yt(u.id);
  push('update', SEED.year, [ytChange(promoted, { ...ytData(promoted), job: 'seniorLecturer', wage: 0.5 })]);
  const deletedRow = yt(T(DELETED_YEAR_TEACHER));
  push('delete', SEED.year, [ytChange(deletedRow, { ...ytData(deletedRow), deletedAt: null })]);
  void batch;
  return out;
}
