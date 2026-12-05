import { createFileRoute } from '@tanstack/react-router';
import { LogPage } from '@/features/log/LogPage';
import { validateLogSearch } from '@/features/log/search';

export const Route = createFileRoute('/years/$yearId/log')({
  validateSearch: validateLogSearch,
  component: YearLog,
});

function YearLog() {
  const { yearId } = Route.useParams();
  return <LogPage key={yearId} yearId={yearId} search={Route.useSearch()} />;
}
