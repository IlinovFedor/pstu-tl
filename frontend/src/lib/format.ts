// Форматирование чисел, дат и времени операций (ui-rules.md, «Плотность», «Тексты»).

const NBSP = ' ';
const num = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 });
const money = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 0 });
const wage = new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

/** 12 400 */
export function formatNumber(n: number): string {
  return num.format(n);
}

/** «36 ч» */
export function formatHours(n: number): string {
  return `${num.format(n)}${NBSP}ч`;
}

/** «0,75 ст.» */
export function formatWage(n: number): string {
  return `${wage.format(n)}${NBSP}ст.`;
}

/** «12 400 ₽» */
export function formatMoney(n: number): string {
  return `${money.format(n)}${NBSP}₽`;
}

/** «+12» / «−8» — знак всегда, минус типографский */
export function formatSigned(n: number): string {
  if (n === 0) return '0';
  return n > 0 ? `+${num.format(n)}` : `−${num.format(-n)}`;
}

const pad = (n: number) => String(n).padStart(2, '0');

/** dd.MM.yyyy HH:mm */
export function formatDateTime(d: Date | string): string {
  const x = typeof d === 'string' ? new Date(d) : d;
  return `${pad(x.getDate())}.${pad(x.getMonth() + 1)}.${x.getFullYear()} ${pad(x.getHours())}:${pad(x.getMinutes())}`;
}

/** dd.MM.yyyy */
export function formatDate(d: Date | string): string {
  const x = typeof d === 'string' ? new Date(d) : d;
  return `${pad(x.getDate())}.${pad(x.getMonth() + 1)}.${x.getFullYear()}`;
}

/** Время создания из UUID v7: первые 48 бит — миллисекунды Unix. Отдельного поля времени в API нет */
export function timeFromUuidV7(id: string): Date {
  const hex = id.replace(/-/g, '').slice(0, 12);
  return new Date(parseInt(hex, 16));
}

/** Учебный год по номеру: 2026 → «2026/27» */
export function formatYearName(name: number): string {
  return `${name}/${String((name + 1) % 100).padStart(2, '0')}`;
}

/** Русское склонение: plural(5, 'запись', 'записи', 'записей') */
export function plural(n: number, one: string, few: string, many: string): string {
  const a = Math.abs(n) % 100;
  const b = a % 10;
  if (a > 10 && a < 20) return many;
  if (b > 1 && b < 5) return few;
  if (b === 1) return one;
  return many;
}
