// Вкладка «Импорт»: форма шахматки (файл, загрузка распределения), ошибки ячеек и список загруженных файлов.
// В URL: «Показать удалённые» и открытая история файла.
import { useState } from 'react';
import { DropZone, FileTrigger } from 'react-aria-components';
import { FileUp } from 'lucide-react';
import { getRouteApi, Link } from '@tanstack/react-router';
import { isApiError } from '@/api/errors';
import {
  useDownload,
  useImportAuthors,
  useImportedFiles,
  useImportFile,
  useImportHistory,
  useToggleImportedFile,
  type ImportCellError,
  type ImportFileResponse,
} from '@/api/queries/files';
import { useYears } from '@/api/queries/common';
import type { S } from '@/api/types';
import { cx } from '@/lib/cx';
import { formatDateTime, formatYearName, timeFromUuidV7 } from '@/lib/format';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { FormError } from '@/ui/DataState';
import { Checkbox } from '@/ui/fields';
import { HistoryDrawer } from '@/ui/HistoryDrawer';
import { Icon } from '@/ui/Icon';
import { useToast } from '@/ui/Toast';
import { CellErrors } from './CellErrors';
import { FileTable } from './FileTable';
import { FilesScreen, ListTitle } from './FilesScreen';

function cellsOf(error: unknown): ImportCellError[] {
  if (!isApiError(error) || error.status !== 400) return [];
  return (error.body as S<'ImportError'> | undefined)?.cells ?? [];
}

const contentText = (f: ImportFileResponse) => (f.teacherHours ? 'план и распределение' : 'только план');

const route = getRouteApi('/years/$yearId/import');

export function ImportPage() {
  const { yearId } = route.useParams();
  // key: форма и результат загрузки одного года не переносятся в другой
  return <ImportScreen key={yearId} yearId={yearId} />;
}

function ImportScreen({ yearId }: { yearId: string }) {
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const showDeleted = !!search.deleted;
  const historyId = search.history ?? null;
  const onHistory = (id: string | null) => void navigate({ search: (s) => ({ ...s, history: id ?? undefined }) });
  const year = useYears(true).data?.find((y) => y.id === yearId);
  const yearLabel = year ? `год ${formatYearName(year.name)}` : 'текущий год';
  const files = useImportedFiles(yearId, showDeleted);
  // новые сверху
  const list = files.data && [...files.data].sort((a, b) => b.id.localeCompare(a.id));
  const authors = useImportAuthors(yearId, list?.map((f) => f.id) ?? []);
  const history = useImportHistory(yearId, historyId);
  const upload = useImportFile(yearId);
  const toggle = useToggleImportedFile(yearId);
  const download = useDownload(yearId);
  const confirm = useConfirm();
  const toast = useToast();

  const [file, setFile] = useState<File | null>(null);
  const [teacherHours, setTeacherHours] = useState(false);
  // в году одна живая шахматка: новую грузят после удаления текущей
  const live = files.data?.find((f) => !f.deletedAt);

  const pick = (f: File | null) => {
    setFile(f);
    upload.reset();
  };

  const submit = async () => {
    if (!file) return;
    const ok = await confirm({
      title: 'Загрузить шахматку',
      text: (
        <>
          Загрузить «{file.name}» в {yearLabel}. Строки сведутся с записями года по семестру, дисциплине, группам,
          подгруппе и виду занятий: найденные записи, в том числе удалённые вместе с прошлой шахматкой, восстановятся
          с планом из файла, остальные строки создадут записи.{' '}
          {teacherHours
            ? 'Основные назначения преподавателей в найденных записях заменятся часами из файла, доп. нагрузка останется.'
            : 'Назначения преподавателей не меняются.'}
        </>
      ),
      action: 'Загрузить',
    });
    if (!ok) return;
    upload.mutate(
      { file, teacherHours },
      {
        onSuccess: () => {
          setFile(null);
          setTeacherHours(false);
        },
      },
    );
  };

  const toggleFile = async (f: ImportFileResponse) => {
    const restore = !!f.deletedAt;
    const ok = await confirm({
      title: restore ? 'Восстановить файл импорта' : 'Удалить файл импорта',
      text: restore
        ? `Восстановить «${f.name}». Записи файла вернутся к состоянию после импорта, более поздние правки этих записей будут перезаписаны (они останутся в истории). Если в году есть другая шахматка, сначала удалите её.`
        : `Удалить «${f.name}». Созданные ею записи будут помечены удалёнными вместе с распределением: следующая шахматка сведёт их с новым планом. Записи, которые она нашла и восстановила, вернутся к состоянию до её загрузки, распределение после неё перезапишется (останется в истории). Справочники не меняются.`,
      action: restore ? 'Восстановить' : 'Удалить',
    });
    if (!ok) return;
    toggle.mutate(f, { onError: (e) => toast.error(e, restore ? 'Файл не восстановлен' : 'Файл не удалён') });
  };

  const cells = cellsOf(upload.error);
  const historyName = files.data?.find((f) => f.id === historyId)?.name;

  return (
    <FilesScreen
      title="Импорт шахматки"
      showDeleted={showDeleted}
      onShowDeleted={(v) => void navigate({ search: (s) => ({ ...s, deleted: v || undefined }), replace: true })}
      form={
        <>
          <form
            className="flex shrink-0 flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              void submit();
            }}
          >
            <DropZone
              aria-label="Файл шахматки"
              getDropOperation={() => 'copy'}
              onDrop={(e) => {
                const item = e.items.find((i) => i.kind === 'file');
                if (item?.kind === 'file') void item.getFile().then(pick);
              }}
              className="flex h-12 items-center gap-3 rounded-sm border border-dashed border-border px-2 data-[drop-target]:border-accent data-[drop-target]:bg-selected"
            >
              <FileTrigger acceptedFileTypes={['.xlsm', '.xlsx']} onSelect={(l) => l?.[0] && pick(l[0])}>
                <Button icon={<Icon as={FileUp} />}>Выбрать файл</Button>
              </FileTrigger>
              <span className={cx('min-w-0 truncate', !file && 'text-muted')} title={file?.name}>
                {file ? file.name : 'или перетащите .xlsm сюда'}
              </span>
            </DropZone>

            <Checkbox isSelected={teacherHours} onChange={setTeacherHours}>
              Загрузить распределение — часы из колонок преподавателей
            </Checkbox>

            <div className="flex items-center gap-3">
              <Button type="submit" variant="primary" isDisabled={!file || !!live || upload.isPending}>
                Загрузить
              </Button>
              {upload.isPending && <span className="text-muted">Загрузка…</span>}
              {upload.isSuccess && (
                <span role="status" className="min-w-0 truncate">
                  Файл «{upload.data.file.name}» загружен.{' '}
                  <Link to="/years/$yearId/log" params={{ yearId }} className="text-accent hover:text-hover">
                    Журнал
                  </Link>
                </span>
              )}
              {live && !upload.isPending ? (
                <span className="min-w-0 truncate text-sm text-muted" title={live.name}>
                  Сначала удалите шахматку «{live.name}»
                </span>
              ) : (
                !file && !upload.isSuccess && <span className="text-sm text-muted">Выберите файл шахматки</span>
              )}
            </div>
            <FormError error={upload.error} />
          </form>
          {cells.length > 0 && <CellErrors cells={cells} />}
        </>
      }
      listHeader={<ListTitle>Загруженные файлы</ListTitle>}
      list={
        <FileTable
          label="Файлы импорта"
          isLoading={files.isLoading}
          error={files.error}
          onRetry={() => void files.refetch()}
          empty="Файлы ещё не загружались"
          rows={list?.map((f) => ({
            id: f.id,
            title: f.name,
            subtitle: `${formatDateTime(timeFromUuidV7(f.id))} · ${authors.get(f.id) ?? '—'} · ${contentText(f)}`,
            deleted: !!f.deletedAt,
            onDownload: () =>
              download.mutate(
                { kind: 'import', fileId: f.id, name: f.name },
                { onError: (e) => toast.error(e, 'Файл не скачан') },
              ),
            onToggle: () => void toggleFile(f),
            onHistory: () => onHistory(f.id),
          }))}
        />
      }
    >
      <HistoryDrawer
        isOpen={!!historyId}
        onClose={() => onHistory(null)}
        title={historyName ? `История · ${historyName}` : 'История файла'}
        entries={history.data}
        isLoading={history.isLoading}
        error={history.error}
        onRetry={() => void history.refetch()}
      />
    </FilesScreen>
  );
}
