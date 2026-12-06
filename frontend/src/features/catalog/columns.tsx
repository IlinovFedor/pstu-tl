// Колонки таблиц справочников. У всех — название; у аудиторий и групп ещё их поля.
import { useMemo } from 'react';
import { createColumnHelper } from '@tanstack/react-table';
import type { CatalogEntity } from '@/api/queries/catalog';
import { useCatalog } from '@/api/queries/common';
import type { CatalogKind } from '@/api/queries/keys';
import { groupTypeShort, studyFormOf } from '@/lib/labels';
import { Deleted, FormTag, RefName, Tag } from '@/ui/StatusBadge';
import { entityName } from './spec';

const col = createColumnHelper<CatalogEntity>();

const nameColumn = (header: string) =>
  col.accessor(entityName, {
    id: 'name',
    header,
    cell: ({ row: { original: x }, getValue }) => (
      <span className="flex min-w-0 items-center gap-2" title={getValue()}>
        <span className="truncate">
          <Deleted deleted={!!x.deletedAt}>{getValue()}</Deleted>
        </span>
        {'groupType' in x && <FormTag form={studyFormOf(x.groupType)} />}
        {x.deletedAt && <Tag tone="muted">удалено</Tag>}
      </span>
    ),
  });

/** Ссылка на другой справочник: удалённое зачёркнуто, ошибкой не считается */
const Name = ({ item }: { item: { name: string; deletedAt: string | null } | undefined }) => (
  <span title={item?.name}>{item ? <RefName r={item} /> : '…'}</span>
);

export function useColumns(kind: CatalogKind) {
  const faculties = useCatalog('faculties', true);
  const departments = useCatalog('departments', true);
  const specializations = useCatalog('specializations', true);

  return useMemo(() => {
    const itemIn = <T extends { id: string }>(list: T[] | undefined, id: string) => list?.find((x) => x.id === id);

    if (kind === 'classrooms') {
      return [
        nameColumn('Название'),
        col.accessor((x) => ('building' in x ? x.building.name : ''), {
          id: 'building',
          header: 'Корпус',
          size: 240,
          cell: ({ row: { original: x } }) => ('building' in x ? <RefName r={x.building} /> : null),
        }),
      ];
    }
    if (kind === 'groups') {
      return [
        nameColumn('Группа'),
        col.accessor((x) => ('groupType' in x ? groupTypeShort[x.groupType] : ''), { id: 'type', header: 'Тип', size: 56 }),
        // имена из других справочников — в cell: значения accessor таблица кэширует и после их загрузки не пересчитывает
        col.display({
          id: 'unit',
          header: 'Фак. / кафедра',
          size: 128,
          cell: ({ row: { original: x } }) => {
            if ('facultyId' in x) return <Name item={itemIn(faculties.data, x.facultyId)} />;
            return 'snr' in x ? <Name item={itemIn(departments.data, x.departmentId)} /> : null;
          },
        }),
        col.display({
          id: 'specialization',
          header: 'Специальность',
          size: 128,
          cell: ({ row: { original: x } }) =>
            'groupType' in x ? <Name item={itemIn(specializations.data, x.specializationId)} /> : null,
        }),
        col.accessor((x) => ('yearOfEnrollment' in x ? String(x.yearOfEnrollment) : ''), {
          id: 'year',
          header: 'Набор',
          size: 72,
          meta: { align: 'right' },
        }),
        col.accessor((x) => ('snr' in x ? x.snr : 'sequenceNumber' in x ? String(x.sequenceNumber) : ''), {
          id: 'number',
          header: '№ / СНР',
          size: 88,
          meta: { align: 'right' },
        }),
      ];
    }
    return [nameColumn('Название')];
  }, [kind, faculties.data, departments.data, specializations.data]);
}
