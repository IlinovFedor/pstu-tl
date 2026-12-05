import { createFileRoute } from '@tanstack/react-router';
import { FilesPage } from '@/features/files/FilesPage';

export type FilesSearch = {
  /** показывать удалённые файлы */
  deleted?: boolean;
  /** файл импорта, чья история открыта */
  history?: string;
};

export const Route = createFileRoute('/years/$yearId/files')({
  validateSearch: (s: Record<string, unknown>): FilesSearch => ({
    deleted: s.deleted === true || s.deleted === 'true' ? true : undefined,
    history: typeof s.history === 'string' ? s.history : undefined,
  }),
  component: FilesPage,
});
