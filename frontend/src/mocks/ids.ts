// Детерминированные UUID v7 для сида и новые id для мутаций.
// Первые 48 бит — миллисекунды (lib/format.ts → timeFromUuidV7), версия 7, вариант 8.

function hex(n: number, len: number) {
  return n.toString(16).padStart(len, '0').slice(-len);
}

/** UUID v7 из времени и порядкового номера: uuid7(Date.parse('2026-11-20T10:00'), 3) */
export function uuid7(ms: number, n: number): string {
  const t = hex(ms, 12);
  return `${t.slice(0, 8)}-${t.slice(8, 12)}-7${hex(n >> 12, 3)}-8${hex(n & 0xfff, 3)}-${hex(n, 12)}`;
}

/** Время создания сущностей сида — 01.09.2025 */
const SEED_EPOCH = Date.UTC(2025, 8, 1, 6, 0, 0);

/** Id сущности сида: вид (1..15) и номер. Одинаков при каждом запуске, им можно пользоваться в ссылках `pnpm shots` */
export function seedId(kind: number, n: number): string {
  return uuid7(SEED_EPOCH + kind * 1000, n);
}

let counter = 0;
/** Новый id «сейчас» — для созданных в моке сущностей и операций */
export function newId(): string {
  counter += 1;
  return uuid7(Date.now(), counter);
}

/** Виды сущностей сида — первый аргумент seedId */
export const KIND = {
  year: 1,
  faculty: 2,
  department: 3,
  building: 4,
  classroom: 5,
  specialization: 6,
  group: 7,
  discipline: 8,
  user: 9,
  record: 10,
  fileImport: 11,
  fileExport: 12,
  fileReport: 13,
  yearTeacher: 14,
} as const;

/** Опорные id сида для ссылок и снимков */
export const SEED = {
  /** 2025/26 — прошлый год */
  yearPrev: seedId(KIND.year, 1),
  /** 2026/27 — текущий год, в нём основная нагрузка */
  year: seedId(KIND.year, 2),
  /** «Базы данных»: 19 записей, недораспределение, перераспределение, пометка */
  disciplineBig: seedId(KIND.discipline, 1),
  /** «Информатика»: распределена полностью */
  disciplineComplete: seedId(KIND.discipline, 2),
  /** Перегруженный преподаватель (Петров П. П.) */
  teacherOverloaded: seedId(KIND.user, 2),
  /** Был в составе только прошлого года (доцент, 0,75 ст.) */
  teacherPrevOnly: seedId(KIND.user, 16),
  /** Ни в одном составе: при добавлении в год нужна должность */
  userNoStaff: seedId(KIND.user, 17),
  /** Текущий пользователь мока, диспетчер года. Логин orlova.ms, пароль demo */
  dispatcher: seedId(KIND.user, 100),
  /** Запись «Базы данных» с перераспределением (Лаб, подгр. 2) */
  recordOver: seedId(KIND.record, 4),
  /** Группа АСУ-23-1б */
  group: seedId(KIND.group, 1),
} as const;
