import { createFileRoute } from '@tanstack/react-router';
import { ReportsPage } from '@/features/files/ReportsPage';

export const Route = createFileRoute('/years/$yearId/reports')({
  validateSearch: (s: Record<string, unknown>): { deleted?: boolean } => ({
    deleted: s.deleted === true || s.deleted === 'true' ? true : undefined,
  }),
  component: ReportsPage,
});
