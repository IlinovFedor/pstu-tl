// Преподаватель: строка его калькуляции, записи с колонкой «Дисциплина» и панель записи.
// ← и → переключают соседнего преподавателя в порядке ведомости (с её поиском и фильтром).
import { useEffect, useMemo, useState } from 'react';
import { getRouteApi, Link } from '@tanstack/react-router';
import { ChevronLeft, ChevronRight } from 'lucide-react';
import { useYears } from '@/api/queries/common';
import { useTeacherCalculations, useYearCalculations } from '@/api/queries/teachers';
import { cx } from '@/lib/cx';
import { formatWage } from '@/lib/format';
import { jobLabel } from '@/lib/labels';
import { IconButton } from '@/ui/Button';
import { ErrorState, SkeletonRows } from '@/ui/DataState';
import { Icon } from '@/ui/Icon';
import { Panel } from '@/ui/Panel';
import { Tag } from '@/ui/StatusBadge';
import { TeacherRecords } from './TeacherRecords';
import { goneLabel, groupTeachers } from './view';

const route = getRouteApi('/years/$yearId/teachers/$teacherId');

export function TeacherPage() {
  const { yearId, teacherId } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const detail = useTeacherCalculations(yearId, teacherId);
  const sheet = useYearCalculations(yearId);
  const years = useYears(true);
  const tolerance = years.data?.find((y) => y.id === yearId)?.wageTolerance;

  const q = search.q ?? '';
  const dev = !!search.dev;
  const order = useMemo(() => {
    const rows = sheet.data?.summaryTeachers ?? [];
    const ids = (f: { q: string; dev: boolean }) => groupTeachers(rows, f, tolerance).flatMap((g) => g.rows.map((r) => r.userId));
    const filtered = ids({ q, dev });
    // преподаватель мог выпасть из фильтра после правки — тогда листаем всю ведомость
    return filtered.includes(teacherId) ? filtered : ids({ q: '', dev: false });
  }, [sheet.data, q, dev, tolerance, teacherId]);
  const index = order.indexOf(teacherId);
  const prev = index > 0 ? order[index - 1] : undefined;
  const next = index >= 0 ? order[index + 1] : undefined;

  const go = (id: string | undefined) => {
    if (id)
      void navigate({
        params: { yearId, teacherId: id },
        search: { q: search.q, dev: search.dev },
        replace: true,
      });
  };
  const back = () =>
    void navigate({
      to: '/years/$yearId/teachers',
      params: { yearId },
      search: { q: search.q, dev: search.dev, t: teacherId },
    });

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
      if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
      // в полях, диалогах и списках стрелки заняты своим
      if ((e.target as HTMLElement).closest('input, textarea, [role=dialog], [role=alertdialog], [role=listbox], [role=menu]'))
        return;
      e.preventDefault();
      go(e.key === 'ArrowLeft' ? prev : next);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  const [toolbarSlot, setToolbarSlot] = useState<HTMLDivElement | null>(null);
  const t = detail.data?.teacher;
  const gone = t && goneLabel(t);

  return (
    <Panel
      aria-label="Преподаватель"
      className="h-full"
      bodyClassName="flex min-h-0 flex-1 flex-col"
      title={t ? <span className={cx(gone && 'text-muted line-through')}>{t.user.name}</span> : 'Преподаватель'}
      meta={
        t && (
          <span className="flex items-center gap-2">
            <span className="tnum">
              {jobLabel[t.job]}
              {t.wage !== null && ` · ${formatWage(t.wage)}`}
            </span>
            {gone && (
              <Tag tone="muted" title={gone.title}>
                {gone.label}
              </Tag>
            )}
            <Link
              to="/years/$yearId/staff"
              params={{ yearId }}
              search={{ id: t.userId, deleted: t.deletedAt ? true : undefined }}
              className="text-accent hover:text-hover"
            >
              Править в составе
            </Link>
          </span>
        )
      }
      actions={
        <>
          <div ref={setToolbarSlot} className="mr-4 flex items-center gap-2" />
          <Link
            to="/years/$yearId/teachers"
            params={{ yearId }}
            search={{ q: search.q, dev: search.dev, t: teacherId }}
            className="mr-2 text-accent hover:text-hover"
          >
            К ведомости
          </Link>
          {index >= 0 && (
            <span className="tnum text-sm text-muted">
              {index + 1} из {order.length}
            </span>
          )}
          <IconButton compact label="Предыдущий преподаватель (←)" isDisabled={!prev} onPress={() => go(prev)}>
            <Icon as={ChevronLeft} />
          </IconButton>
          <IconButton compact label="Следующий преподаватель (→)" isDisabled={!next} onPress={() => go(next)}>
            <Icon as={ChevronRight} />
          </IconButton>
        </>
      }
    >
      {detail.error && !detail.data ? (
        <ErrorState error={detail.error} onRetry={() => void detail.refetch()} />
      ) : !detail.data ? (
        <SkeletonRows rows={12} />
      ) : (
        <TeacherRecords
          key={teacherId}
          yearId={yearId}
          data={detail.data}
          tolerance={tolerance}
          recordId={search.record}
          onRecordChange={(record) => void navigate({ search: (s) => ({ ...s, record }), replace: true })}
          filter={search.rq ?? ''}
          onFilterChange={(rq) => void navigate({ search: (s) => ({ ...s, rq: rq || undefined }), replace: true })}
          onLeave={back}
          toolbarSlot={toolbarSlot}
        />
      )}
    </Panel>
  );
}
