// Заглушка: экран делает агент «Преподаватели» (docs/frontend/screens.md). Агент заменяет этот файл.
import { createFileRoute } from '@tanstack/react-router';
import { ScreenStub } from '@/ui/ScreenStub';

export const Route = createFileRoute('/years/$yearId/teachers/$teacherId')({
  component: () => <ScreenStub title="Преподаватель" brief="Преподаватели" />,
});
