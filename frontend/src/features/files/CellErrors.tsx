// Ошибки ячеек шахматки из ответа 400 ImportError
import type { ImportCellError } from '@/api/queries/files';
import { formatNumber } from '@/lib/format';
import { importCellErrorLabel } from '@/lib/labels';

const th = 'sticky top-0 h-7 truncate border-b border-border bg-surface px-2 text-left text-sm font-medium text-muted';
const td = 'h-7 border-b border-border px-2 align-middle';

export function CellErrors({ cells }: { cells: ImportCellError[] }) {
  return (
    <div className="flex flex-col">
      <div className="pb-1 text-sm text-muted">Ошибки в файле: {formatNumber(cells.length)}. Ничего не загружено.</div>
      <div className="scroll-y max-h-52" tabIndex={0} role="region" aria-label="Ошибки ячеек">
        <table className="w-full table-fixed text-base">
          <thead>
            <tr>
              <th className={`${th} w-32`}>Лист</th>
              <th className={`${th} w-16`}>Ячейка</th>
              <th className={`${th} w-28`}>Значение</th>
              <th className={th}>Что не так</th>
            </tr>
          </thead>
          <tbody>
            {cells.map((c, i) => (
              <tr key={i}>
                <td className={`${td} truncate`} title={c.sheet}>
                  {c.sheet}
                </td>
                <td className={`${td} tnum`}>{c.cell}</td>
                <td className={`${td} truncate`} title={c.value}>
                  {c.value || '—'}
                </td>
                <td className={`${td} truncate`} title={importCellErrorLabel[c.code]}>
                  {importCellErrorLabel[c.code]}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
