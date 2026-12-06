// Нижняя панель сравнения: записи выбранной дисциплины в семестре за оба года рядом.
import { X } from 'lucide-react';
import { Link } from '@tanstack/react-router';
import { useDiffRecords } from '@/api/queries/year';
import type { RecordResponse, YearResponse } from '@/api/types';
import { cx } from '@/lib/cx';
import { formatNumber, formatYearName } from '@/lib/format';
import { recordTypeShort, subgroupLabel, termLabel } from '@/lib/labels';
import { IconButton } from '@/ui/Button';
import { EmptyState, ErrorState, SkeletonRows } from '@/ui/DataState';
import { Icon } from '@/ui/Icon';
import { Panel } from '@/ui/Panel';
import { GroupTypeTag } from '@/ui/StatusBadge';
import { assignmentLabel, compareRecords, subgroupShort, useGroupTypes } from '../records/view';
import type { DiffRow } from './diffView';

export function DiffRecords({
  yearId,
  targetYearId,
  row,
  onClose,
}: {
  yearId: string;
  targetYearId: string;
  row: DiffRow;
  onClose: () => void;
}) {
  const records = useDiffRecords(yearId, targetYearId, row.discipline.id);
  const data = records.data;

  return (
    <Panel
      aria-label="Записи за оба года"
      title={`${row.discipline.name} · ${termLabel[row.term]}`}
      className="h-72 shrink-0"
      bodyClassName="flex min-h-0 flex-1"
      actions={
        <IconButton compact label="Закрыть (Esc в таблице)" onPress={onClose}>
          <Icon as={X} />
        </IconButton>
      }
    >
      {records.error && !data ? (
        <ErrorState error={records.error} onRetry={() => void records.refetch()} />
      ) : !data ? (
        <div className="flex-1">
          <SkeletonRows rows={5} />
        </div>
      ) : (
        <>
          <YearRecords year={data.currentYear} disciplineId={row.discipline.id} records={data.currentRecords.filter((r) => r.term === row.term)} />
          <YearRecords
            year={data.targetYear}
            disciplineId={row.discipline.id}
            records={data.targetRecords.filter((r) => r.term === row.term)}
            className="border-l border-border"
          />
        </>
      )}
    </Panel>
  );
}

function YearRecords({
  year,
  disciplineId,
  records,
  className,
}: {
  year: YearResponse;
  disciplineId: string;
  records: RecordResponse[];
  className?: string;
}) {
  const typeOf = useGroupTypes();
  const sorted = [...records].sort(compareRecords);
  const name = formatYearName(year.name);
  return (
    <div className={cx('scroll-y min-w-0 flex-1', className)} tabIndex={0} aria-label={`Записи ${name}`} role="region">
      <table className="w-full table-fixed text-base">
        <colgroup>
          <col />
          <col style={{ width: 52 }} />
          <col style={{ width: 56 }} />
          <col style={{ width: 56 }} />
          <col style={{ width: '44%' }} />
        </colgroup>
        <thead className="sticky top-0 bg-surface text-left text-sm text-muted">
          <tr>
            <th className="h-7 truncate border-b border-border px-2 font-medium">
              <Link
                to="/years/$yearId/disciplines/{-$disciplineId}"
                params={{ yearId: year.id, disciplineId }}
                className="text-accent hover:text-hover"
              >
                {name}
              </Link>{' '}
              · группы
            </th>
            <th className="border-b border-border px-2 text-center font-medium" title="Подгруппа; пусто — обе подгруппы">
              Подгр.
            </th>
            <th className="border-b border-border px-2 font-medium">Вид</th>
            <th className="border-b border-border px-2 text-right font-medium">Часы</th>
            <th className="border-b border-border px-2 font-medium">Преподаватели</th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((r) => {
            const teachers = r.teachers.map(assignmentLabel).join('\n');
            return (
              <tr key={r.id} className="h-7 [&>td]:py-1 [&>td]:align-top">
                <td className="border-b border-border px-2">
                  {r.groups.map((g) => (
                    <span key={g.group.id} className="flex items-center gap-1.5">
                      <GroupTypeTag type={typeOf(g.group.id)} />
                      <span className="min-w-0 break-words">{g.group.name}</span>
                    </span>
                  ))}
                </td>
                <td className="border-b border-border px-2 text-center" title={subgroupLabel[r.subgroup]}>
                  {subgroupShort(r.subgroup)}
                </td>
                <td className="border-b border-border px-2">{recordTypeShort[r.recordType]}</td>
                <td className="tnum border-b border-border px-2 text-right">{formatNumber(r.hours)}</td>
                <td className="border-b border-border px-2 break-words whitespace-pre-line">
                  {teachers || <span className="text-muted">не назначены</span>}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {!sorted.length && <EmptyState>В {name} в этом семестре записей нет</EmptyState>}
    </div>
  );
}
