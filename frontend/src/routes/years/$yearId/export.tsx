import { createFileRoute } from '@tanstack/react-router';
import { ExportPage } from '@/features/files/ExportPage';

export const Route = createFileRoute('/years/$yearId/export')({
  validateSearch: (s: Record<string, unknown>): { deleted?: boolean } => ({
    deleted: s.deleted === true || s.deleted === 'true' ? true : undefined,
  }),
  component: ExportPage,
});
