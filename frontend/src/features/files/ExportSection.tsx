// Экспорт: «Сформировать» и список файлов. У FileExportResponse нет имени — файл называется по времени из id.
import { useDownload, useCreateExport, useExportedFiles, useToggleExportedFile, type ExportFileResponse } from '@/api/queries/files';
import { formatDateTime, timeFromUuidV7 } from '@/lib/format';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { FormError } from '@/ui/DataState';
import { Panel } from '@/ui/Panel';
import { useToast } from '@/ui/Toast';
import { FileTable } from './FileTable';

export function ExportSection({ yearId, showDeleted }: { yearId: string; showDeleted: boolean }) {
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
    <Panel
      aria-label="Экспорт"
      title="Экспорт"
      className="w-[300px] shrink-0 border-l border-l-border"
      bodyClassName="flex min-h-0 flex-1 flex-col"
    >
      <div className="flex shrink-0 flex-col gap-2 px-3 pb-3">
        <div className="flex items-center gap-3">
          <Button variant="primary" isDisabled={create.isPending} onPress={() => create.mutate()}>
            Сформировать
          </Button>
          {create.isPending && <span className="text-muted">Формируется…</span>}
        </div>
        <FormError error={create.error} />
      </div>
      <h3 className="shrink-0 border-t border-border px-3 pt-2 pb-1 text-sm font-medium text-muted">Сформированные файлы</h3>
      <div className="min-h-0 flex-1">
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
      </div>
    </Panel>
  );
}
