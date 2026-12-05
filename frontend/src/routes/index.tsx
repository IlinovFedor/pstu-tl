// «/» ведёт в последний использованный год, а если его нет — в самый поздний
import { createFileRoute, redirect } from '@tanstack/react-router';
import { yearsQuery } from '@/api/queries/common';
import { pickDefaultYear } from '@/shell/year';

export const Route = createFileRoute('/')({
  beforeLoad: async ({ context }) => {
    const years = await context.queryClient.ensureQueryData(yearsQuery());
    const y = pickDefaultYear(years);
    if (!y) throw redirect({ to: '/years' });
    throw redirect({ to: '/years/$yearId/disciplines/{-$disciplineId}', params: { yearId: y.id } });
  },
});
