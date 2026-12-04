// Изменение одной сущности в операции: было → стало по полям. Общий для истории (HistoryDrawer) и ленты «Журнал».
import type { ReactNode } from 'react';
import { useCatalog, useYears, usersQuery } from '@/api/queries/common';
import type { LogChange, S } from '@/api/types';
import { useQuery } from '@tanstack/react-query';
import { formatDateTime, formatHours, formatYearName } from '@/lib/format';
import {
  entityTypeLabel,
  importModeLabel,
  recordTypeShort,
  requirementShort,
  roleLabel,
  studyFormLabel,
  subgroupLabel,
  termLabel,
} from '@/lib/labels';
import { cx } from '@/lib/cx';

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
  role: 'Роль',
  wage: 'Ставка',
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
  mode: 'Режим',
  zeroForms: 'Обнулить формы',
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
    case 'role':
      return roleLabel[v as S<'UserRole'>] ?? String(v);
    case 'term':
      return termLabel[v as 1 | 2] ?? String(v);
    case 'recordType':
      return recordTypeShort[v as S<'RecordType'>] ?? String(v);
    case 'mode':
      return importModeLabel[v as S<'ImportMode'>] ?? String(v);
    case 'zeroForms':
      return (v as S<'StudyForm'>[]).map((f) => studyFormLabel[f]).join(', ') || '—';
    case 'requirements':
      return (v as S<'ClassroomRequirement'>[]).map((r) => requirementShort[r]).join(', ') || '—';
    case 'groups':
      return (
        (v as S<'RecordGroup'>[])
          .map((g) => `${names('group', g.groupId)}${g.subgroup ? `, ${subgroupLabel[g.subgroup]}` : ''}`)
          .join('; ') || '—'
      );
    case 'teachers':
      return (
        (v as S<'TeacherHours'>[])
          .map((t) => `${t.teacher?.name ?? names('user', t.teacherId)} ${formatHours(t.hours)}${t.isExtra ? ' доп' : ''}`)
          .join(', ') || '—'
      );
    case 'name':
      return typeof v === 'number' ? formatYearName(v) : String(v);
    case 'yearId':
      return yearName(v as string);
    default:
      return String(v);
  }
}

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
          <span className="truncate font-medium">{change.entity.name}</span>
        </div>
      )}
      {headline && <div className="text-muted">{headline}</div>}
      {keys.length > 0 && (
        <dl className="grid grid-cols-[minmax(96px,max-content)_1fr] gap-x-3 gap-y-0.5">
          {keys.map((k) => (
            <Row key={k} label={fieldLabel[k] ?? k}>
              {prev !== null && (
                <>
                  <span className="text-muted line-through">{formatValue(k, prev[k], names, yearName)}</span>
                  <span className="mx-1 text-muted">→</span>
                </>
              )}
              <span>{formatValue(k, next[k], names, yearName)}</span>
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
