// Каркас «таблица + панель формы справа 360px»: справочники, пользователи, годы.
// Слева — панель со списком (поиск, фильтры, таблица), справа — форма выбранного или создаваемого.
import type { ReactNode } from 'react';
import { Panel } from './Panel';

export function CatalogLayout({
  title,
  meta,
  actions,
  toolbar,
  table,
  form,
  formTitle,
  formActions,
  aside,
}: {
  title: ReactNode;
  meta?: ReactNode;
  /** Справа в шапке таблицы: «+ Создать», «Показать удалённые» */
  actions?: ReactNode;
  /** Поиск и фильтры над таблицей */
  toolbar?: ReactNode;
  /** Обычно ui/DataTable */
  table: ReactNode;
  /** Форма выбранного объекта; null — панель с подсказкой */
  form: ReactNode;
  formTitle?: ReactNode;
  /** Справа в шапке формы: индикатор сохранения, «История», «Удалить» */
  formActions?: ReactNode;
  /** Узкая колонка слева (например, список справочников) */
  aside?: ReactNode;
}) {
  return (
    <div className="flex h-full min-h-0">
      {aside && <div className="flex w-52 shrink-0 flex-col border-r border-border">{aside}</div>}
      <Panel title={title} meta={meta} actions={actions} toolbar={toolbar} className="flex-1" bodyClassName="min-h-0 flex-1">
        {table}
      </Panel>
      <Panel title={formTitle ?? 'Карточка'} actions={formActions} className="w-[360px] shrink-0 border-l border-l-border" bodyClassName="scroll-y px-3 pb-3">
        {form ?? <div className="py-2 text-muted">Выберите строку в таблице или создайте новую.</div>}
      </Panel>
    </div>
  );
}
