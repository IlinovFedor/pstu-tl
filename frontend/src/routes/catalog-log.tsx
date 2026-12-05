import { createFileRoute } from '@tanstack/react-router';
import { LogPage } from '@/features/log/LogPage';
import { validateLogSearch } from '@/features/log/search';

export const Route = createFileRoute('/catalog-log')({
  validateSearch: validateLogSearch,
  component: CatalogLog,
});

function CatalogLog() {
  return <LogPage yearId={null} search={Route.useSearch()} />;
}
