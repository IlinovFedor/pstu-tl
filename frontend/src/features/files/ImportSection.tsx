// Импорт РНК: форма (файл, режим, обнуление форм), ошибки ячеек и список загруженных файлов.
import { useState } from 'react';
import { DropZone, FileTrigger, Radio, RadioGroup } from 'react-aria-components';
import { Circle, CircleDot, FileUp } from 'lucide-react';
import { Link } from '@tanstack/react-router';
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
  type ImportMode,
} from '@/api/queries/files';
import type { S, StudyForm } from '@/api/types';
import { cx } from '@/lib/cx';
import { formatDateTime, timeFromUuidV7 } from '@/lib/format';
import { importModeLabel, studyFormLabel } from '@/lib/labels';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { FormError } from '@/ui/DataState';
import { Checkbox } from '@/ui/fields';
import { HistoryDrawer } from '@/ui/HistoryDrawer';
import { Icon } from '@/ui/Icon';
import { Panel } from '@/ui/Panel';
import { useToast } from '@/ui/Toast';
import { CellErrors } from './CellErrors';
import { FileTable } from './FileTable';

const modes: { id: ImportMode; hint: string }[] = [
  { id: 'replace', hint: 'файл содержит полное состояние' },
  { id: 'increment', hint: 'файл содержит дельты со знаком' },
];
const studyForms = Object.keys(studyFormLabel) as StudyForm[];

function cellsOf(error: unknown): ImportCellError[] {
  if (!isApiError(error) || error.status !== 400) return [];
  return (error.body as S<'ImportError'> | undefined)?.cells ?? [];
}

const modeText = (f: ImportFileResponse) =>
  importModeLabel[f.mode] +
  (f.zeroForms.length ? `, обнулены: ${f.zeroForms.map((z) => studyFormLabel[z].toLowerCase()).join(', ')}` : '');

export function ImportSection({
  yearId,
  yearLabel,
  showDeleted,
  historyId,
  onHistory,
}: {
  yearId: string;
  yearLabel: string;
  showDeleted: boolean;
  historyId: string | null;
  onHistory: (id: string | null) => void;
}) {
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
  const [mode, setMode] = useState<ImportMode | null>(null);
  const [zero, setZero] = useState<StudyForm[]>([]);

  const pick = (f: File | null) => {
    setFile(f);
    upload.reset();
  };

  const submit = async () => {
    if (!file || !mode) return;
    const zeroForms = mode === 'replace' ? zero : [];
    const ok = await confirm({
      title: 'Загрузить файл РНК',
      text: (
        <>
          Загрузить «{file.name}» в {yearLabel} в режиме «{importModeLabel[mode]}».{' '}
          {mode === 'replace'
            ? 'Записи года, которые есть в файле, будут заменены, остальные из файла — созданы.'
            : 'Значения файла будут прибавлены к записям года или вычтены из них.'}
          {zeroForms.length > 0 &&
            ` Записи форм «${zeroForms.map((z) => studyFormLabel[z]).join('», «')}», которых нет в файле, будут удалены.`}{' '}
          Назначения преподавателей не меняются.
        </>
      ),
      action: 'Загрузить',
    });
    if (!ok) return;
    upload.mutate(
      { file, mode, zeroForms },
      {
        onSuccess: () => {
          setFile(null);
          setMode(null);
          setZero([]);
        },
      },
    );
  };

  const toggleFile = async (f: ImportFileResponse) => {
    const restore = !!f.deletedAt;
    const ok = await confirm({
      title: restore ? 'Восстановить файл импорта' : 'Удалить файл импорта',
      text: restore
        ? `Восстановить «${f.name}». Записи файла вернутся к состоянию после импорта, более поздние правки этих записей будут перезаписаны (они останутся в истории).`
        : `Удалить «${f.name}». Записи файла вернутся к состоянию до импорта, созданные им записи будут удалены, более поздние правки этих записей перезаписаны (они останутся в истории). Справочники и назначения не меняются.`,
      action: restore ? 'Восстановить' : 'Удалить',
    });
    if (!ok) return;
    toggle.mutate(f, { onError: (e) => toast.error(e, restore ? 'Файл не восстановлен' : 'Файл не удалён') });
  };

  const cells = cellsOf(upload.error);
  const historyName = files.data?.find((f) => f.id === historyId)?.name;

  return (
    <Panel aria-label="Импорт" title="Импорт РНК" className="flex-1" bodyClassName="flex min-h-0 flex-1 flex-col">
      <form
        className="flex shrink-0 flex-col gap-2 px-3 pb-3"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <DropZone
          aria-label="Файл РНК"
          getDropOperation={() => 'copy'}
          onDrop={(e) => {
            const item = e.items.find((i) => i.kind === 'file');
            if (item?.kind === 'file') void item.getFile().then(pick);
          }}
          className="flex h-12 items-center gap-3 rounded-sm border border-dashed border-border px-2 outline-none data-[drop-target]:border-accent data-[drop-target]:bg-selected data-[focus-visible]:outline-2 data-[focus-visible]:outline-focus"
        >
          <FileTrigger acceptedFileTypes={['.xls']} onSelect={(l) => l?.[0] && pick(l[0])}>
            <Button icon={<Icon as={FileUp} />}>Выбрать файл</Button>
          </FileTrigger>
          <span className={cx('min-w-0 truncate', !file && 'text-muted')} title={file?.name}>
            {file ? file.name : 'или перетащите .xls сюда'}
          </span>
        </DropZone>

        <RadioGroup
          aria-label="Режим загрузки"
          value={mode}
          onChange={(v) => {
            setMode(v as ImportMode);
            upload.reset();
          }}
          className="flex flex-col"
        >
          {modes.map((m) => (
            <Radio key={m.id} value={m.id} className="group flex h-7 cursor-default items-center gap-2 outline-none">
              <span className="flex shrink-0 rounded-xs text-muted group-data-[focus-visible]:outline-2 group-data-[focus-visible]:outline-focus group-data-[selected]:text-accent">
                <Icon as={mode === m.id ? CircleDot : Circle} />
              </span>
              <span>{importModeLabel[m.id]}</span>
              <span className="truncate text-sm text-muted">{m.hint}</span>
            </Radio>
          ))}
        </RadioGroup>

        <fieldset className="flex flex-wrap items-center gap-x-4 gap-y-1">
          <legend className="mb-1 text-sm font-medium text-muted">
            Обнулить строки, которых нет в файле (только «{importModeLabel.replace}»)
          </legend>
          {studyForms.map((f) => (
            <Checkbox
              key={f}
              isDisabled={mode !== 'replace'}
              isSelected={mode === 'replace' && zero.includes(f)}
              onChange={(v) => setZero((z) => (v ? [...z, f] : z.filter((x) => x !== f)))}
            >
              {studyFormLabel[f]}
            </Checkbox>
          ))}
        </fieldset>

        <div className="flex items-center gap-3">
          <Button type="submit" variant="primary" isDisabled={!file || !mode || upload.isPending}>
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
          {!file && !upload.isSuccess && <span className="text-sm text-muted">Выберите файл и режим</span>}
        </div>
        <FormError error={upload.error} />
      </form>

      {cells.length > 0 && <CellErrors cells={cells} />}

      <h3 className="shrink-0 border-t border-border px-3 pt-2 pb-1 text-sm font-medium text-muted">Загруженные файлы</h3>
      <div className="min-h-0 flex-1">
        <FileTable
          label="Файлы импорта"
          isLoading={files.isLoading}
          error={files.error}
          onRetry={() => void files.refetch()}
          empty="Файлы ещё не загружались"
          rows={list?.map((f) => ({
            id: f.id,
            title: f.name,
            subtitle: `${formatDateTime(timeFromUuidV7(f.id))} · ${authors.get(f.id) ?? '—'} · ${modeText(f)}`,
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
      </div>

      <HistoryDrawer
        isOpen={!!historyId}
        onClose={() => onHistory(null)}
        title={historyName ? `История · ${historyName}` : 'История файла'}
        entries={history.data}
        isLoading={history.isLoading}
        error={history.error}
        onRetry={() => void history.refetch()}
      />
    </Panel>
  );
}
