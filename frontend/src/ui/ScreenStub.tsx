// Заглушка экрана, который ещё делает агент экрана. Навигация ведёт сюда, пока экран не готов.
import { Panel } from './Panel';

export function ScreenStub({ title, brief }: { title: string; brief: string }) {
  return (
    <Panel title={title} className="h-full">
      <div className="px-3 py-2 text-muted">
        Экран в работе. Бриф — раздел «{brief}» в <code>docs/frontend/screens.md</code>.
      </div>
    </Panel>
  );
}
