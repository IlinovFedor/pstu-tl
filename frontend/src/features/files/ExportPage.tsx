// Вкладка «Экспорт»: «Сформировать» и список файлов. В URL: «Показать удалённые». У FileExportResponse нет имени — файл называется по времени из id.
import { getRouteApi } from '@tanstack/react-router';
import { useDownload, useCreateExport, useExportedFiles, useToggleExportedFile, type ExportFileResponse } from '@/api/queries/files';
import { formatDateTime, timeFromUuidV7 } from '@/lib/format';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { FormError } from '@/ui/DataState';
import { useToast } from '@/ui/Toast';
import { FileTable } from './FileTable';
import { FilesScreen, ListTitle } from './FilesScreen';

const route = getRouteApi('/years/$yearId/export');

export function ExportPage() {
  const { yearId } = route.useParams();
  return <ExportScreen key={yearId} yearId={yearId} />;
}

function ExportScreen({ yearId }: { yearId: string }) {
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  const files = useExportedFiles(yearId, showDeleted);
  const create = useCreateExport(yearId);
  const toggle = useToggleExportedFile(yearId);
  const download = useDownload(yearId);
  const confirm = useConfirm();
  const toast = useToast();
  const list = files.data && [...files.data].sort((a, b) => b.id.localeCompare(a.id));

  const toggleFile = async (f: ExportFileResponse, name: string) => {
    const restore = !!f.deletedAt;
    const ok = await confirm({
      title: restore ? 'Восстановить файл экспорта' : 'Удалить файл экспорта',
      text: `${restore ? 'Восстановить' : 'Удалить'} файл «${name}». Данные года не меняются.`,
      action: restore ? 'Восстановить' : 'Удалить',
    });
    if (!ok) return;
    toggle.mutate(f, { onError: (e) => toast.error(e, restore ? 'Файл не восстановлен' : 'Файл не удалён') });
  };

  return (
    <FilesScreen
      title="Экспорт"
      showDeleted={showDeleted}
      onShowDeleted={(v) => void navigate({ search: (s) => ({ ...s, deleted: v || undefined }), replace: true })}
      form={
        <>
          <div className="flex items-center gap-3">
            <Button variant="primary" isDisabled={create.isPending} onPress={() => create.mutate()}>
              Сформировать
            </Button>
            {create.isPending && <span className="text-muted">Формируется…</span>}
          </div>
          <FormError error={create.error} />
        </>
      }
      listHeader={<ListTitle>Сформированные файлы</ListTitle>}
      list={
        <FileTable
          label="Файлы экспорта"
          isLoading={files.isLoading}
          error={files.error}
          onRetry={() => void files.refetch()}
          empty="Экспорт ещё не формировался"
          rows={list?.map((f) => {
            const at = formatDateTime(timeFromUuidV7(f.id));
            const name = `Экспорт ${at}`;
            return {
              id: f.id,
              title: at,
              subtitle: 'XLSX',
              deleted: !!f.deletedAt,
              onDownload: () =>
                download.mutate(
                  { kind: 'export', fileId: f.id, name: `${name.replace(/:/g, '-')}.xlsx` },
                  { onError: (e) => toast.error(e, 'Файл не скачан') },
                ),
              onToggle: () => void toggleFile(f, name),
            };
          })}
        />
      }
    />
  );
}
