// Экран «Дисциплины»: master-detail. Слева список дисциплин года, справа записи выбранной дисциплины.
// Состояние экрана — в URL: дисциплина в path, поиск, фильтры, «Показать удалённые», активная запись и фильтр
// записей в search. «Показать удалённые» один на экран: дисциплину, у которой остались только удалённые
// записи без распределения, иначе было бы не открыть.
import { useRef, useState } from 'react';
import { getRouteApi } from '@tanstack/react-router';
import { useYearDisciplines } from '@/api/queries/disciplines';
import { EmptyState } from '@/ui/DataState';
import { Panel } from '@/ui/Panel';
import { DisciplineDetail, type DisciplineDetailHandle } from './DisciplineDetail';
import { DisciplineList, type ListFilter } from './DisciplineList';

const route = getRouteApi('/years/$yearId/disciplines/{-$disciplineId}');

export function DisciplinesPage() {
  const { yearId, disciplineId } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  const list = useYearDisciplines(yearId, showDeleted);
  const detail = useRef<DisciplineDetailHandle>(null);
  const listBox = useRef<HTMLDivElement>(null);
  const [panelCollapsed, setPanelCollapsed] = useState(false);

  const filter: ListFilter = {
    q: search.q ?? '',
    incomplete: !!search.incomplete,
    errors: !!search.errors,
    withDeleted: !!search.withDeleted,
    flagged: !!search.flagged,
  };

  const setFilter = (p: Partial<ListFilter>) =>
    void navigate({
      search: (s) => ({
        ...s,
        q: (p.q ?? s.q) || undefined,
        incomplete: (p.incomplete ?? s.incomplete) || undefined,
        errors: (p.errors ?? s.errors) || undefined,
        withDeleted: (p.withDeleted ?? s.withDeleted) || undefined,
        flagged: (p.flagged ?? s.flagged) || undefined,
      }),
      replace: true,
    });

  const setShowDeleted = (v: boolean) => void navigate({ search: (s) => ({ ...s, deleted: v || undefined }), replace: true });

  const selectDiscipline = (id: string, recordId?: string) =>
    void navigate({
      params: { yearId, disciplineId: id },
      search: (s) => ({
        q: s.q,
        incomplete: s.incomplete,
        errors: s.errors,
        withDeleted: s.withDeleted,
        flagged: s.flagged,
        deleted: s.deleted,
        record: recordId,
      }),
      replace: true,
    });

  return (
    <div className="flex h-full min-h-0">
      <div ref={listBox} className="contents">
        <DisciplineList
          data={list.data}
          isLoading={list.isLoading}
          error={list.error}
          onRetry={() => void list.refetch()}
          filter={filter}
          onFilterChange={setFilter}
          showDeleted={showDeleted}
          onShowDeletedChange={setShowDeleted}
          activeId={disciplineId ?? null}
          onActiveChange={(id) => selectDiscipline(id)}
          onOpen={() => detail.current?.focusTable()}
        />
      </div>
      {disciplineId ? (
        <DisciplineDetail
          key={disciplineId}
          ref={detail}
          yearId={yearId}
          disciplineId={disciplineId}
          showDeleted={showDeleted}
          recordId={search.record}
          onRecordChange={(record) => void navigate({ search: (s) => ({ ...s, record }), replace: true })}
          filter={search.rq ?? ''}
          onFilterChange={(rq) => void navigate({ search: (s) => ({ ...s, rq: rq || undefined }), replace: true })}
          panelCollapsed={panelCollapsed}
          onTogglePanel={() => setPanelCollapsed((x) => !x)}
          onGoToDiscipline={selectDiscipline}
          onLeave={() => listBox.current?.querySelector<HTMLElement>('[role=grid]')?.focus()}
        />
      ) : (
        <Panel title="Записи" className="min-w-0 flex-1">
          <EmptyState>Выберите дисциплину в списке слева: стрелками или мышью, Enter переводит фокус в записи.</EmptyState>
        </Panel>
      )}
    </div>
  );
}
