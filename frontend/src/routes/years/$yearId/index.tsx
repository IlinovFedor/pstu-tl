import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/years/$yearId/')({
  beforeLoad: ({ params }) => {
    throw redirect({ to: '/years/$yearId/disciplines/{-$disciplineId}', params });
  },
});
