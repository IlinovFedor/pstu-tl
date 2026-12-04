// Заглушка: экран делает агент «Пользователи» (docs/frontend/screens.md). Агент заменяет этот файл.
import { createFileRoute } from '@tanstack/react-router';
import { ScreenStub } from '@/ui/ScreenStub';

export const Route = createFileRoute('/users')({
  component: () => <ScreenStub title="Пользователи" brief="Пользователи" />,
});
