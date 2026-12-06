// Вкладка «Отчёты» по преподавателям: форма и список файлов DOCX, «Скачать всё zip». В URL: «Показать удалённые».
import { useState } from 'react';
import { getRouteApi } from '@tanstack/react-router';
import { Archive } from 'lucide-react';
import { useCreateReports, useDownload, useReports, useToggleReport, type ReportFileResponse } from '@/api/queries/files';
import { useYearTeacherItems } from '@/api/queries/staff';
import { formatDate, formatDateTime, plural, timeFromUuidV7 } from '@/lib/format';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { FormError } from '@/ui/DataState';
import { Checkbox } from '@/ui/fields';
import { Icon } from '@/ui/Icon';
import { useToast } from '@/ui/Toast';
import { FileTable } from './FileTable';
import { FilesScreen, ListTitle } from './FilesScreen';
import { SurnamePicker } from './SurnamePicker';

const route = getRouteApi('/years/$yearId/reports');

export function ReportsPage() {
  const { yearId } = route.useParams();
  // key: выбор преподавателей одного года не переносится в другой
  return <ReportsScreen key={yearId} yearId={yearId} />;
}

function ReportsScreen({ yearId }: { yearId: string }) {
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  const reports = useReports(yearId, showDeleted);
  const teachers = useYearTeacherItems(yearId);
  const create = useCreateReports(yearId);
  const toggle = useToggleReport(yearId);
  const download = useDownload(yearId);
  const confirm = useConfirm();
  const toast = useToast();

  const [include, setInclude] = useState<string[]>([]);
  const [exclude, setExclude] = useState<string[]>([]);
  const [isProject, setProject] = useState(false);
  const [overwrite, setOverwrite] = useState(false);

  const names = new Map(reports.data?.teachers.map((t) => [t.userId, t.user.name]));
  const list = reports.data && [...reports.data.files].sort((a, b) => b.id.localeCompare(a.id));
  const latest = list?.find((f) => !f.deletedAt);
  const latestAt = latest && timeFromUuidV7(latest.id);
  const teacherList = teachers.items;

  const submit = async () => {
    if (overwrite) {
      const ok = await confirm({
        title: 'Сформировать отчёты с перезаписью',
        text: `Существующие файлы отчётов ${
          include.length ? `преподавателей: ${include.join(', ')}` : 'всех выбранных преподавателей'
        }${exclude.length ? ` (кроме: ${exclude.join(', ')})` : ''} будут перезаписаны.`,
        action: 'Сформировать',
      });
      if (!ok) return;
    }
    create.mutate({ include, exclude, isProject, overwrite });
  };

  const toggleFile = async (f: ReportFileResponse, name: string) => {
    const restore = !!f.deletedAt;
    const ok = await confirm({
      title: restore ? 'Восстановить отчёт' : 'Удалить отчёт',
      text: `${restore ? 'Восстановить' : 'Удалить'} отчёт «${name}» от ${formatDateTime(timeFromUuidV7(f.id))}.`,
      action: restore ? 'Восстановить' : 'Удалить',
    });
    if (!ok) return;
    toggle.mutate(f, { onError: (e) => toast.error(e, restore ? 'Отчёт не восстановлен' : 'Отчёт не удалён') });
  };

  const created = create.data?.files.length;

  return (
    <FilesScreen
      title="Отчёты"
      showDeleted={showDeleted}
      onShowDeleted={(v) => void navigate({ search: (s) => ({ ...s, deleted: v || undefined }), replace: true })}
      form={
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
        >
          <div className="grid grid-cols-2 gap-3">
            <SurnamePicker label="Включить преподавателей" placeholder="Фамилия" teachers={teacherList} value={include} onChange={setInclude} />
            <SurnamePicker label="Исключить преподавателей" placeholder="Фамилия" teachers={teacherList} value={exclude} onChange={setExclude} />
          </div>
          <div className="flex items-center gap-4">
            <Checkbox isSelected={isProject} onChange={setProject}>
              Проект отчёта
            </Checkbox>
            <Checkbox isSelected={overwrite} onChange={setOverwrite}>
              Перезаписывать
            </Checkbox>
          </div>
          <div className="flex items-center gap-3">
            <Button type="submit" variant="primary" isDisabled={create.isPending}>
              Сформировать
            </Button>
            {create.isPending && <span className="text-muted">Формируется…</span>}
            {created !== undefined && (
              <span role="status">
                {created
                  ? `Сформировано: ${created} ${plural(created, 'отчёт', 'отчёта', 'отчётов')}`
                  : 'Новых отчётов нет'}
              </span>
            )}
          </div>
          <FormError error={create.error} />
        </form>
      }
      listHeader={
        <>
          <ListTitle>Файлы DOCX{latestAt && ` · в архиве отчёты за ${formatDate(latestAt)}`}</ListTitle>
          <Button
            compact
            icon={<Icon as={Archive} />}
            isDisabled={!latestAt}
            onPress={() =>
              latestAt &&
              download.mutate(
                { kind: 'zip', date: latestAt.toISOString(), name: `Отчёты ${formatDate(latestAt)}.zip` },
                { onError: (e) => toast.error(e, 'Архив не скачан') },
              )
            }
          >
            Скачать всё zip
          </Button>
        </>
      }
      list={
        <FileTable
          label="Файлы отчётов"
          isLoading={reports.isLoading}
          error={reports.error}
          onRetry={() => void reports.refetch()}
          empty="Отчётов нет"
          rows={list?.map((f) => {
            const name = names.get(f.teacherId) ?? '—';
            return {
              id: f.id,
              title: name,
              subtitle: formatDateTime(timeFromUuidV7(f.id)),
              deleted: !!f.deletedAt,
              onDownload: () =>
                download.mutate(
                  { kind: 'report', fileId: f.id, name: `${name}.docx` },
                  { onError: (e) => toast.error(e, 'Отчёт не скачан') },
                ),
              onToggle: () => void toggleFile(f, name),
            };
          })}
        />
      }
    />
  );
}
