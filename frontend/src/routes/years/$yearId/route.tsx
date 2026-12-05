// Раздел года: запоминает год как последний использованный
import { useEffect } from 'react';
import { createFileRoute, Outlet } from '@tanstack/react-router';
import { lastYear } from '@/shell/year';

export const Route = createFileRoute('/years/$yearId')({
  component: YearLayout,
});

function YearLayout() {
  const { yearId } = Route.useParams();
  useEffect(() => lastYear.set(yearId), [yearId]);
  return <Outlet />;
}
