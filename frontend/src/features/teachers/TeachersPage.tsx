// Сводная ведомость ППС. Состояние в URL: поиск, фильтр «с отклонением», активная строка.
import { useMemo, useRef } from 'react';
import { getRouteApi, Link } from '@tanstack/react-router';
import { useYears } from '@/api/queries/common';
import { useYearCalculations } from '@/api/queries/teachers';
import { formatHours, formatNumber } from '@/lib/format';
import { Button } from '@/ui/Button';
import { EmptyState, ErrorState, SkeletonRows } from '@/ui/DataState';
import { Checkbox, SearchInput } from '@/ui/fields';
import { Panel } from '@/ui/Panel';
import { CalcTable, type CalcSummary } from './CalcTable';
import { deviation, goneLabel, groupTeachers } from './view';

const route = getRouteApi('/years/$yearId/teachers/');

export function TeachersPage() {
  const { yearId } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const sheet = useYearCalculations(yearId);
  const years = useYears(true);
  const tolerance = years.data?.find((y) => y.id === yearId)?.wageTolerance;
  const tableWrap = useRef<HTMLDivElement>(null);

  const q = search.q ?? '';
  const dev = !!search.dev;
  const data = sheet.data;
  const groups = useMemo(
    () => groupTeachers(data?.summaryTeachers ?? [], { q, dev }, tolerance),
    [data, q, dev, tolerance],
  );
  const devCount = data?.summaryTeachers.filter((t) => deviation(t, tolerance)).length ?? 0;

  const setSearch = (p: { q?: string; dev?: boolean; t?: string }) =>
    void navigate({
      search: (s) => {
        const next = { ...s, ...p };
        return { q: next.q || undefined, dev: next.dev || undefined, t: next.t };
      },
      replace: true,
    });

  const open = (teacherId: string) =>
    void navigate({
      to: '/years/$yearId/teachers/$teacherId',
      params: { yearId, teacherId },
      search: { q: search.q, dev: search.dev },
    });

  const summaries: CalcSummary[] = data
    ? [
        { id: 'tier1', label: 'Итого: ассист. и ст. преп.', calc: data.summaryTier1 },
        { id: 'tier2', label: 'Итого: доценты', calc: data.summaryTier2 },
        { id: 'tier3', label: 'Итого: проф., зав. каф. и деканы', calc: data.summaryTier3 },
        {
          id: 'overall',
          label: 'Всего',
          title: 'Все строки ведомости, включая удалённых пользователей и удалённых из состава года',
          calc: data.summaryOverall,
        },
        {
          id: 'incomplete',
          label: 'Не распределено',
          title: 'Нераспределённые часы записей года',
          calc: data.summaryIncomplete,
          kind: 'incomplete',
        },
      ]
    : [];

  return (
    <Panel
      aria-label="Сводная ведомость ППС"
      className="h-full"
      title="Сводная ведомость ППС"
      meta={data && <span className="tnum">{formatNumber(data.summaryTeachers.length)}</span>}
      bodyClassName="min-h-0 flex-1"
      toolbar={
        <>
          <SearchInput className="w-60" placeholder="Поиск преподавателя" value={q} onChange={(v) => setSearch({ q: v })} />
          <Checkbox isSelected={dev} onChange={(v) => setSearch({ dev: v })}>
            С отклонением <span className="tnum text-muted">{devCount}</span>
          </Checkbox>
          {tolerance !== undefined && (
            <span className="ml-auto text-sm text-muted">
              Допуск ±{formatHours(tolerance)} · итоги считаются по всем преподавателям
            </span>
          )}
        </>
      }
    >
      {sheet.error && !data ? (
        <ErrorState error={sheet.error} onRetry={() => void sheet.refetch()} />
      ) : !data ? (
        <SkeletonRows rows={12} />
      ) : (
        <div
          ref={tableWrap}
          className="flex h-full min-h-0 flex-col"
          // клик по строке переводит клавиатуру в таблицу
          onClick={(e) => {
            if (!(e.target as HTMLElement).closest('a')) tableWrap.current?.querySelector<HTMLElement>('[role=grid]')?.focus({ preventScroll: true });
          }}
        >
          <div className="min-h-0">
            <CalcTable
              label="Ведомость"
              groups={groups}
              summaries={summaries}
              tolerance={tolerance}
              activeId={search.t ?? null}
              onActiveChange={(t) => setSearch({ t })}
              onOpen={open}
              onEscape={() => setSearch({ t: undefined })}
              renderName={(r) => (
                <Link
                  to="/years/$yearId/teachers/$teacherId"
                  params={{ yearId, teacherId: r.userId }}
                  search={{ q: search.q, dev: search.dev }}
                  tabIndex={-1}
                  className={goneLabel(r) ? 'hover:text-hover' : 'text-accent hover:text-hover'}
                >
                  {r.user.name}
                </Link>
              )}
            />
          </div>
          {!groups.length && (
            <EmptyState
              action={
                data.summaryTeachers.length > 0 ? (
                  <Button compact onPress={() => setSearch({ q: '', dev: false })}>
                    Сбросить фильтр
                  </Button>
                ) : (
                  <Link to="/years/$yearId/staff" params={{ yearId }} className="text-accent hover:text-hover">
                    Добавить в состав года
                  </Link>
                )
              }
            >
              {data.summaryTeachers.length ? 'Нет преподавателей по фильтру' : 'В составе года нет преподавателей'}
            </EmptyState>
          )}
        </div>
      )}
    </Panel>
  );
}
