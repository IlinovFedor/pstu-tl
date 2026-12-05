// /catalog ведёт в первый справочник. Файл принадлежит агенту «Справочники»
import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/catalog/')({
  beforeLoad: () => {
    throw redirect({ to: '/catalog/$kind/{-$id}', params: { kind: 'faculties' } });
  },
});
