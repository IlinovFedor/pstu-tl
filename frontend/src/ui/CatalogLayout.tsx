// Каркас «таблица + панель формы справа 360px»: справочники, пользователи, годы.
// Слева — панель со списком (поиск, фильтры, таблица), справа — форма выбранного или создаваемого.
// Esc в форме возвращает фокус в таблицу (поле с несохранённой правкой сначала откатывает её само).
import { useRef, type KeyboardEvent, type ReactNode } from 'react';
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
  const tableBox = useRef<HTMLDivElement>(null);
  const onFormKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'Escape' || e.defaultPrevented || (e.target as HTMLElement).ariaExpanded === 'true') return;
    tableBox.current?.querySelector<HTMLElement>('[role=grid]')?.focus();
  };
  return (
    <div className="flex h-full min-h-0">
      {aside && <div className="flex w-52 shrink-0 flex-col border-r border-border">{aside}</div>}
      <Panel title={title} meta={meta} actions={actions} toolbar={toolbar} className="flex-1" bodyClassName="min-h-0 flex-1">
        <div ref={tableBox} className="contents">
          {table}
        </div>
      </Panel>
      <div className="contents" onKeyDown={onFormKeyDown}>
        <Panel
          title={formTitle ?? 'Карточка'}
          actions={formActions}
          className="w-[360px] shrink-0 border-l border-l-border"
          bodyClassName="scroll-y px-3 pb-3"
        >
          {form ?? <div className="py-2 text-muted">Выберите строку в таблице или создайте новую.</div>}
        </Panel>
      </div>
    </div>
  );
}
