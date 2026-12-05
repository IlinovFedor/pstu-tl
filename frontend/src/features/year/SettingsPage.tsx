// «Год»: три колонки — параметры (автосохранение), автозаполнение, автоудаление.
import { getRouteApi, Link } from '@tanstack/react-router';
import { useYears } from '@/api/queries/common';
import { formatYearName } from '@/lib/format';
import { EmptyState, ErrorState, SkeletonRows } from '@/ui/DataState';
import { Panel } from '@/ui/Panel';
import { SaveIndicator, useSaveStatus } from '@/ui/save';
import { WarnTag } from '@/ui/StatusBadge';
import type { YearResponse } from '@/api/types';
import { AutofillSection, AutoremoveSection } from './AutoSections';
import { ParamsFields } from './ParamsFields';

const route = getRouteApi('/years/$yearId/settings');

export function SettingsPage() {
  const { yearId } = route.useParams();
  const years = useYears(true);
  const year = years.data?.find((y) => y.id === yearId);

  if (!year) {
    return (
      <Panel title="Год" className="h-full">
        {years.error && !years.data ? (
          <ErrorState error={years.error} onRetry={() => void years.refetch()} />
        ) : !years.data ? (
          <SkeletonRows rows={5} />
        ) : (
          <EmptyState>Учебный год не найден.</EmptyState>
        )}
      </Panel>
    );
  }
  // key: формы и результаты одного года не переносятся в другой
  return <Settings key={year.id} year={year} years={years.data ?? []} />;
}

function Settings({ year, years }: { year: YearResponse; years: YearResponse[] }) {
  const save = useSaveStatus();
  return (
    <div className="flex h-full min-h-0">
      <Panel
        aria-label="Параметры года"
        title={`Параметры года ${formatYearName(year.name)}`}
        actions={<SaveIndicator state={save.state} />}
        className="flex-1"
        bodyClassName="scroll-y px-3 pb-3"
      >
        <div className="flex flex-col gap-3">
          {year.deletedAt && (
            <div>
              <WarnTag>год удалён</WarnTag>{' '}
              <Link to="/years" search={{ id: year.id, deleted: true }} className="text-accent hover:text-hover">
                Восстановить на «Годах»
              </Link>
            </div>
          )}
          <ParamsFields year={year} track={save.track} />
        </div>
      </Panel>
      <AutofillSection year={year} years={years} />
      <AutoremoveSection year={year} />
    </div>
  );
}
