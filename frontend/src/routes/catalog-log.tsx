// Заглушка: экран делает агент «Журнал» (docs/frontend/screens.md). Агент заменяет этот файл.
import { createFileRoute } from '@tanstack/react-router';
import { ScreenStub } from '@/ui/ScreenStub';

export const Route = createFileRoute('/catalog-log')({
  component: () => <ScreenStub title="Журнал справочников" brief="Журнал" />,
});
