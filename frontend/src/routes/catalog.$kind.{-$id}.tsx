// Заглушка: экран делает агент «Справочники» (docs/frontend/screens.md). Агент заменяет этот файл.
import { createFileRoute } from '@tanstack/react-router';
import { ScreenStub } from '@/ui/ScreenStub';

export const Route = createFileRoute('/catalog/$kind/{-$id}')({
  component: () => <ScreenStub title="Справочники" brief="Справочники" />,
});
