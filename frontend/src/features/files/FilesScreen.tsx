// Общая раскладка вкладок «Импорт», «Экспорт», «Отчёты»: сверху форма, под ней список файлов.
// «Показать удалённые» — в шапке панели.
import type { ReactNode } from 'react';
import { Checkbox } from '@/ui/fields';
import { Panel } from '@/ui/Panel';

export function FilesScreen({
  title,
  showDeleted,
  onShowDeleted,
  form,
  listHeader,
  list,
  children,
}: {
  title: string;
  showDeleted: boolean;
  onShowDeleted: (v: boolean) => void;
  /** Левая колонка: форма и её результат */
  form: ReactNode;
  /** Строка над списком: заголовок и действия со всем списком */
  listHeader: ReactNode;
  list: ReactNode;
  /** Диалоги и выезжающие панели экрана */
  children?: ReactNode;
}) {
  return (
    <Panel
      aria-label={title}
      title={title}
      actions={
        <Checkbox isSelected={showDeleted} onChange={onShowDeleted}>
          Показать удалённые
        </Checkbox>
      }
      className="h-full"
      bodyClassName="flex min-h-0 flex-1 flex-col"
    >
      <div className="flex max-w-[720px] shrink-0 flex-col gap-2 px-3 pb-3">{form}</div>
      <div className="flex min-h-8 shrink-0 items-center gap-2 border-t border-border px-3 pt-1 pb-1">{listHeader}</div>
      <div className="min-h-0 flex-1">{list}</div>
      {children}
    </Panel>
  );
}

export function ListTitle({ children }: { children: ReactNode }) {
  return <h3 className="mr-auto truncate text-sm font-medium text-muted">{children}</h3>;
}
