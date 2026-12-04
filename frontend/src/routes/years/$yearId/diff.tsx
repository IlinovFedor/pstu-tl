// Заглушка: экран делает агент «Год, годы и сравнение» (docs/frontend/screens.md). Агент заменяет этот файл.
import { createFileRoute } from '@tanstack/react-router';
import { ScreenStub } from '@/ui/ScreenStub';

export const Route = createFileRoute('/years/$yearId/diff')({
  validateSearch: (s: Record<string, unknown>): { target?: string } => ({
    target: typeof s.target === 'string' ? s.target : undefined,
  }),
  component: () => <ScreenStub title="Сравнение с другим годом" brief="Год, годы и сравнение" />,
});
