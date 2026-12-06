// Описание семи справочников: названия и поля `*Request` схемы. Форма и таблица общие, различия — только здесь.
import type { CatalogEntity, CatalogRequest } from '@/api/queries/catalog';
import type { CatalogKind } from '@/api/queries/keys';
import type { GroupType } from '@/api/types';
import { groupTypeShort, groupTypes } from '@/lib/labels';

export type Value = string | number | null;
export type Values = Record<string, Value>;

export type FieldDef = { key: string; label: string; hint?: string } & (
  | { type: 'text' }
  | { type: 'int'; min?: number; max?: number }
  | { type: 'ref'; ref: CatalogKind }
  | { type: 'enum'; options: readonly string[]; optionLabel?: Record<string, string> }
);

export type KindSpec = {
  title: string;
  /** «Новый факультет» */
  newTitle: string;
  /** винительный падеж для подтверждений: «Удалить кафедру» */
  accusative: string;
  /** Поля запроса; у групп набор зависит от типа */
  fields: (v: Values) => FieldDef[];
  defaults?: Values;
};

const nameOnly = (title: string, newTitle: string, accusative: string): KindSpec => ({
  title,
  newTitle,
  accusative,
  fields: () => [{ key: 'name', label: 'Название', type: 'text' }],
});

const groupType: FieldDef = { key: 'groupType', label: 'Тип группы', type: 'enum', options: groupTypes, optionLabel: groupTypeShort };
const enrollment: FieldDef = {
  key: 'yearOfEnrollment',
  label: 'Год набора',
  type: 'int',
  min: 1000,
  max: 9999,
  hint: 'Четыре цифры, например 2023',
};

export const specs: Record<CatalogKind, KindSpec> = {
  faculties: nameOnly('Факультеты', 'Новый факультет', 'факультет'),
  departments: nameOnly('Кафедры', 'Новая кафедра', 'кафедру'),
  buildings: nameOnly('Корпуса', 'Новый корпус', 'корпус'),
  classrooms: {
    title: 'Аудитории',
    newTitle: 'Новая аудитория',
    accusative: 'аудиторию',
    fields: () => [
      { key: 'name', label: 'Название', type: 'text' },
      { key: 'buildingId', label: 'Корпус', type: 'ref', ref: 'buildings' },
    ],
  },
  specializations: nameOnly('Специальности', 'Новая специальность', 'специальность'),
  groups: {
    title: 'Группы',
    newTitle: 'Новая группа',
    accusative: 'группу',
    defaults: { groupType: 'bachelor' satisfies GroupType },
    fields: (v) =>
      v.groupType === ('postgraduate' satisfies GroupType)
        ? [
            groupType,
            { key: 'specializationId', label: 'Программа', type: 'ref', ref: 'specializations' },
            { key: 'departmentId', label: 'Кафедра', type: 'ref', ref: 'departments' },
            { key: 'snr', label: 'СНР', type: 'text', hint: 'Строкой, как в РНК' },
            enrollment,
          ]
        : [
            groupType,
            { key: 'facultyId', label: 'Факультет', type: 'ref', ref: 'faculties' },
            { key: 'specializationId', label: 'Специальность', type: 'ref', ref: 'specializations' },
            enrollment,
            { key: 'sequenceNumber', label: 'Номер группы', type: 'int' },
          ],
  },
  disciplines: nameOnly('Дисциплины', 'Новая дисциплина', 'дисциплину'),
};

export const kinds = Object.keys(specs) as CatalogKind[];
export const isKind = (s: string): s is CatalogKind => Object.hasOwn(specs, s);

export const entityName = (x: CatalogEntity): string => ('displayName' in x ? x.displayName : x.name);

/** Значения полей из ответа сервера: у аудитории корпус приходит ссылкой */
export function valuesOf(x: CatalogEntity): Values {
  const raw = x as unknown as Record<string, Value>;
  return 'building' in x ? { ...raw, buildingId: x.building.id } : { ...raw };
}

/** Что не так со значением поля; null — всё в порядке */
export function fieldError(f: FieldDef, v: Value | undefined): string | null {
  if (v === undefined || v === null || (typeof v === 'string' && !v.trim())) {
    return f.type === 'ref' || f.type === 'enum' ? 'Выберите значение' : 'Заполните поле';
  }
  if (f.type !== 'int') return null;
  if (typeof v !== 'number' || !Number.isInteger(v)) return 'Нужно целое число';
  if ((f.min !== undefined && v < f.min) || (f.max !== undefined && v > f.max)) return `От ${f.min} до ${f.max}`;
  return null;
}

/** Тело запроса из значений формы; null, пока заполнено не всё */
export function toRequest(spec: KindSpec, values: Values): CatalogRequest | null {
  const out: Values = {};
  for (const f of spec.fields(values)) {
    const v = values[f.key];
    if (fieldError(f, v)) return null;
    out[f.key] = typeof v === 'string' ? v.trim() : v;
  }
  return out as unknown as CatalogRequest;
}
