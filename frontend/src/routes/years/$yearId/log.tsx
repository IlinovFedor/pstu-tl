// Заглушка: экран делает агент «Журнал» (docs/frontend/screens.md). Агент заменяет этот файл.
import { createFileRoute } from '@tanstack/react-router';
import { ScreenStub } from '@/ui/ScreenStub';

export const Route = createFileRoute('/years/$yearId/log')({
  component: () => <ScreenStub title="Журнал года" brief="Журнал" />,
});
