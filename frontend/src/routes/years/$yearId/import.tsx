import { createFileRoute } from '@tanstack/react-router';
import { ImportPage } from '@/features/files/ImportPage';

export type ImportSearch = {
  /** показывать удалённые файлы */
  deleted?: boolean;
  /** файл импорта, чья история открыта */
  history?: string;
};

export const Route = createFileRoute('/years/$yearId/import')({
  validateSearch: (s: Record<string, unknown>): ImportSearch => ({
    deleted: s.deleted === true || s.deleted === 'true' ? true : undefined,
    history: typeof s.history === 'string' ? s.history : undefined,
  }),
  component: ImportPage,
});
