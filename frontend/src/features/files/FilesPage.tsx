// Экран «Файлы»: три колонки — Импорт, Экспорт, Отчёты. В URL: «Показать удалённые» и открытая история файла.
import { getRouteApi } from '@tanstack/react-router';
import { useYears } from '@/api/queries/common';
import { formatYearName } from '@/lib/format';
import { Checkbox } from '@/ui/fields';
import { ExportSection } from './ExportSection';
import { ImportSection } from './ImportSection';
import { ReportsSection } from './ReportsSection';

const route = getRouteApi('/years/$yearId/files');

export function FilesPage() {
  const { yearId } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const years = useYears(true);
  const year = years.data?.find((y) => y.id === yearId);
  const showDeleted = !!search.deleted;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-9 shrink-0 items-center justify-end px-3">
        <Checkbox
          isSelected={showDeleted}
          onChange={(v) => void navigate({ search: (s) => ({ ...s, deleted: v || undefined }), replace: true })}
        >
          Показать удалённые
        </Checkbox>
      </div>
      {/* key: формы и результаты одного года не переносятся в другой */}
      <div key={yearId} className="flex min-h-0 flex-1">
        <ImportSection
          yearId={yearId}
          yearLabel={year ? `год ${formatYearName(year.name)}` : 'текущий год'}
          showDeleted={showDeleted}
          historyId={search.history ?? null}
          onHistory={(id) => void navigate({ search: (s) => ({ ...s, history: id ?? undefined }) })}
        />
        <ExportSection yearId={yearId} showDeleted={showDeleted} />
        <ReportsSection yearId={yearId} showDeleted={showDeleted} />
      </div>
    </div>
  );
}
