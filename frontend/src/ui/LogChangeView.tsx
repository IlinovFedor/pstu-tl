// Изменение одной сущности в операции: было → стало по полям. Общий для истории (HistoryDrawer) и ленты «Журнал».
import type { ReactNode } from 'react';
import { useCatalog, useYears, usersQuery } from '@/api/queries/common';
import type { GroupType, LogChange, S, Subgroup } from '@/api/types';
import { useQuery } from '@tanstack/react-query';
import { formatDateTime, formatHours, formatWage, formatYearName } from '@/lib/format';
import {
  entityTypeLabel,
  groupTypeShort,
  jobLabel,
  recordTypeShort,
  requirementShort,
  roleLabel,
  subgroupLabel,
  termLabel,
} from '@/lib/labels';
import { cx } from '@/lib/cx';
import { RefName } from './StatusBadge';

/** Подписи полей состояний (`*Data`) всех сущностей */
const fieldLabel: Record<string, string> = {
  name: 'Название',
  deletedAt: 'Удалено',
  buildingId: 'Корпус',
  facultyId: 'Факультет',
  specializationId: 'Специальность',
  departmentId: 'Кафедра',
  yearOfEnrollment: 'Год набора',
  sequenceNumber: 'Номер группы',
  groupType: 'Тип группы',
  snr: 'СНР',
  role: 'Вид учётки',
  job: 'Должность',
  wage: 'Ставка',
  userId: 'Пользователь',
  yearId: 'Год',
  login: 'Логин',
  wageNormalHours: 'Норма часов на ставку',
  extHourlyWageTier1: 'Час заочников, ассистенты и ст. пр.',
  extHourlyWageTier2: 'Час заочников, доценты',
  extHourlyWageTier3: 'Час заочников, профессора',
  wageTolerance: 'Допуск отклонения, ч',
  term: 'Семестр',
  disciplineId: 'Дисциплина',
  groups: 'Группы',
  students: 'Студентов',
  recordType: 'Вид',
  hours: 'Часы',
  stream: 'Поток',
  classroomId: 'Аудитория',
  requirements: 'Требования',
  comment: 'Комментарий',
  beforeWeek1: 'Нед. 1 до смены',
  beforeWeek2: 'Нед. 2 до смены',
  afterWeek1: 'Нед. 1 после смены',
  afterWeek2: 'Нед. 2 после смены',
  teachers: 'Назначения',
  flagged: 'Пометка',
  hash: 'Хеш данных',
  subgroup: 'Подгруппа',
  teacherHours: 'С распределением',
};

type Names = (kind: 'user' | 'faculty' | 'department' | 'building' | 'classroom' | 'specialization' | 'group' | 'discipline', id: string) => string;

/** Имена по id для полей-ссылок. Справочники грузятся с удалёнными */
export function useNames(): Names {
  const users = useQuery(usersQuery({ showDeleted: true }));
  const faculties = useCatalog('faculties', true);
  const departments = useCatalog('departments', true);
  const buildings = useCatalog('buildings', true);
  const classrooms = useCatalog('classrooms', true);
  const specializations = useCatalog('specializations', true);
  const groups = useCatalog('groups', true);
  const disciplines = useCatalog('disciplines', true);
  return (kind, id) => {
    const find = (xs: { id: string; name?: string; displayName?: string }[] | undefined) => {
      const x = xs?.find((i) => i.id === id);
      return x ? (x.displayName ?? x.name ?? id) : '…';
    };
    switch (kind) {
      case 'user':
        return find(users.data);
      case 'faculty':
        return find(faculties.data);
      case 'department':
        return find(departments.data);
      case 'building':
        return find(buildings.data);
      case 'classroom':
        return find(classrooms.data);
      case 'specialization':
        return find(specializations.data);
      case 'group':
        return find(groups.data);
      case 'discipline':
        return find(disciplines.data);
    }
  };
}

function formatValue(field: string, v: unknown, names: Names, yearName: (id: string) => string): string {
  if (v === null || v === undefined || v === '') return '—';
  switch (field) {
    case 'deletedAt':
      return formatDateTime(v as string);
    case 'flagged':
      return v ? 'есть' : 'нет';
    case 'buildingId':
      return names('building', v as string);
    case 'facultyId':
      return names('faculty', v as string);
    case 'specializationId':
      return names('specialization', v as string);
    case 'departmentId':
      return names('department', v as string);
    case 'disciplineId':
      return names('discipline', v as string);
    case 'classroomId':
      return names('classroom', v as string);
    case 'groupType':
      return groupTypeShort[v as GroupType] ?? String(v);
    case 'role':
      return roleLabel[v as S<'UserRole'>] ?? String(v);
    case 'job':
      return jobLabel[v as S<'Job'>] ?? String(v);
    case 'wage':
      return typeof v === 'number' ? formatWage(v) : String(v);
    case 'userId':
      return names('user', v as string);
    case 'term':
      return termLabel[v as 1 | 2] ?? String(v);
    case 'recordType':
      return recordTypeShort[v as S<'RecordType'>] ?? String(v);
    case 'subgroup':
      return subgroupLabel[v as Subgroup] ?? String(v);
    case 'requirements':
      return (v as S<'ClassroomRequirement'>[]).map((r) => requirementShort[r]).join(', ') || '—';
    case 'groups':
      return (v as string[]).map((id) => names('group', id)).join('\n') || '—';
    case 'teachers':
      return (
        (v as S<'TeacherHours'>[])
          .map((t) => `${t.teacher?.name ?? names('user', t.teacherId)} ${formatHours(t.hours)}${t.isExtra ? ' доп' : ''}`)
          .join('\n') || '—'
      );
    case 'name':
      return typeof v === 'number' ? formatYearName(v) : String(v);
    case 'yearId':
      return yearName(v as string);
    default:
      return String(v);
  }
}

/** Поля-списки: элемент на строку, «было» и «стало» — столбиками рядом */
const LISTS = new Set(['groups', 'teachers']);
const LIST = 'inline-block align-top whitespace-pre-line';

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** Было → стало по полям; создание — все поля; удаление и восстановление — одной строкой */
export function LogChangeView({ change, showEntity }: { change: LogChange; showEntity?: boolean }) {
  const names = useNames();
  const years = useYears(true);
  const yearName = (id: string) => {
    const y = years.data?.find((x) => x.id === id);
    return y ? formatYearName(y.name) : id;
  };
  const prev = change.prev as Record<string, unknown> | null;
  const next = change.new as Record<string, unknown>;
  const keys = Object.keys(next).filter((k) => k !== 'deletedAt' && (prev === null ? !isEmpty(next[k]) : !same(prev[k], next[k])));

  let headline: ReactNode = null;
  if (prev === null) headline = 'Создано';
  else if (!prev.deletedAt && next.deletedAt) headline = 'Удалено';
  else if (prev.deletedAt && !next.deletedAt) headline = 'Восстановлено';
  else if (!keys.length) headline = 'Без изменений';

  return (
    <div className="flex flex-col gap-1">
      {showEntity && (
        <div className="flex items-baseline gap-2">
          <span className="text-sm text-muted">{entityTypeLabel[change.entityType]}</span>
          <span className="truncate font-medium">
            <RefName r={change.entity} />
          </span>
        </div>
      )}
      {headline && <div className="text-muted">{headline}</div>}
      {keys.length > 0 && (
        <dl className="grid grid-cols-[minmax(96px,max-content)_1fr] gap-x-3 gap-y-0.5">
          {keys.map((k) => (
            <Row key={k} label={fieldLabel[k] ?? k}>
              {prev !== null && (
                <>
                  <span className={cx('text-muted line-through', LISTS.has(k) && LIST)}>{formatValue(k, prev[k], names, yearName)}</span>
                  <span className="mx-1 text-muted">→</span>
                </>
              )}
              <span className={cx(LISTS.has(k) && LIST)}>{formatValue(k, next[k], names, yearName)}</span>
            </Row>
          ))}
        </dl>
      )}
    </div>
  );
}

function Row({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  return (
    <>
      <dt className="text-sm leading-5 text-muted">{label}</dt>
      <dd className={cx('min-w-0 break-words', className)}>{children}</dd>
    </>
  );
}

const isEmpty = (v: unknown) =>
  v === null || v === undefined || v === '' || v === false || (Array.isArray(v) && v.length === 0) || v === 0;
