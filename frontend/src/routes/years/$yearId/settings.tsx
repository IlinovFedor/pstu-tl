// Заглушка: экран делает агент «Год, годы и сравнение» (docs/frontend/screens.md). Агент заменяет этот файл.
import { createFileRoute } from '@tanstack/react-router';
import { ScreenStub } from '@/ui/ScreenStub';

export const Route = createFileRoute('/years/$yearId/settings')({
  component: () => <ScreenStub title="Год" brief="Год, годы и сравнение" />,
});
