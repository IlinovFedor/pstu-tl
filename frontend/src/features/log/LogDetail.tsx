// Справа: изменения выбранной операции по сущностям и откат.
import { useState, type Ref } from 'react';
import { Link } from '@tanstack/react-router';
import { Undo2 } from 'lucide-react';
import { useLogSet, useRevertLogSet, type LogSetFeedItem } from '@/api/queries/log';
import type { LogSet } from '@/api/types';
import { formatNumber, plural } from '@/lib/format';
import { entityTypeLabel, logSetKindLabel } from '@/lib/labels';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { ErrorState, FormError, SkeletonRows } from '@/ui/DataState';
import { Icon } from '@/ui/Icon';
import { LogChangeView } from '@/ui/LogChangeView';
import { Panel } from '@/ui/Panel';
import { useToast } from '@/ui/Toast';
import { groupChanges, logTime } from './view';
import { RefName } from '@/ui/StatusBadge';

/** Импорт может затронуть тысячи записей, поэтому изменения выводятся порциями */
const PAGE = 100;

const entities = (n: number) => `${formatNumber(n)} ${plural(n, 'сущность', 'сущности', 'сущностей')}`;

/** Что произойдёт при откате (описание RevertLogSet) */
function revertText(op: LogSet) {
  const head = `${logSetKindLabel[op.kind]} от ${logTime(op.id)}, автор — ${op.author.name}`;
  const file = op.changes.find((c) => c.entityType === 'fileImport');
  if (file && (op.kind === 'import' || op.kind === 'fileRestore' || op.kind === 'fileDelete')) {
    const verb = op.kind === 'fileDelete' ? 'восстановит' : 'удалит';
    return (
      <>
        <p>{head}</p>
        <p className="mt-2">
          Откат {verb} файл импорта «{file.entity.name}». В самой операции — {entities(op.changes.length)}.
        </p>
      </>
    );
  }
  const byType = groupChanges(op.changes)
    .map((g) => `${entityTypeLabel[g.type].toLowerCase()}: ${formatNumber(g.changes.length)}`)
    .join(', ');
  const created = op.changes.filter((c) => c.prev === null).length;
  return (
    <>
      <p>{head}</p>
      <p className="mt-2">
        В состояние до операции вернётся {entities(op.changes.length)} ({byType}).
        {created > 0 && ` Из них созданы этой операцией и будут удалены: ${formatNumber(created)}.`}
      </p>
      <p className="mt-2">Более поздние правки этих сущностей будут перезаписаны, но останутся в истории.</p>
    </>
  );
}

export function LogDetail({
  yearId,
  logSetId,
  feed,
  onReverted,
  onBack,
  bodyRef,
}: {
  yearId: string | null;
  logSetId: string;
  feed: LogSetFeedItem[] | undefined;
  onReverted: (id: string) => void;
  /** Esc — вернуть фокус в ленту */
  onBack: () => void;
  bodyRef: Ref<HTMLDivElement>;
}) {
  const query = useLogSet(yearId, logSetId);
  const revert = useRevertLogSet();
  const confirm = useConfirm();
  const toast = useToast();
  const [limit, setLimit] = useState(PAGE);
  const op = query.data;

  const onRevert = async () => {
    if (!op) return;
    revert.reset();
    if (!(await confirm({ title: 'Откатить операцию?', text: revertText(op), action: 'Откатить' }))) return;
    revert.mutate(op.id, {
      onSuccess: (created) => {
        toast.info('Откат выполнен');
        onReverted(created.id);
      },
    });
  };

  const source = op?.revertsLogSetId;
  const sourceItem = feed?.find((o) => o.id === source);

  let left = limit;
  const groups = op ? groupChanges(op.changes) : [];

  return (
    <Panel
      aria-label="Операция"
      className="min-w-0 flex-1"
      title={op ? logSetKindLabel[op.kind] : 'Операция'}
      meta={
        op && (
          <span className="tnum">
            {logTime(op.id)} · {op.author.name} · {entities(op.changes.length)}
          </span>
        )
      }
      actions={
        op && (
          <Button variant="primary" icon={<Icon as={Undo2} />} isDisabled={revert.isPending} onPress={() => void onRevert()}>
            {revert.isPending ? 'Откат…' : 'Откатить'}
          </Button>
        )
      }
      toolbar={
        (source || revert.error) && (
          <div className="flex w-full flex-col gap-2">
            {source && (
              <div>
                <span className="text-muted">Откатывает операцию: </span>
                <Link to="." search={{ op: source }} className="text-accent underline hover:text-hover">
                  {sourceItem ? `${logSetKindLabel[sourceItem.kind]} от ${logTime(source)}` : `от ${logTime(source)}`}
                </Link>
              </div>
            )}
            <FormError error={revert.error} />
          </div>
        )
      }
      bodyClassName="min-h-0 flex-1"
    >
      <div
        ref={bodyRef}
        tabIndex={0}
        aria-label="Изменения"
        className="scroll-y h-full outline-none focus-visible:outline-2 focus-visible:-outline-offset-2"
        onKeyDown={(e) => {
          if (e.key !== 'Escape') return;
          e.preventDefault();
          onBack();
        }}
      >
        {query.error && !op ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : !op ? (
          <SkeletonRows rows={6} height={56} />
        ) : (
          groups.map((g) => {
            const shown = g.changes.slice(0, Math.max(0, left));
            left -= shown.length;
            if (!shown.length) return null;
            return (
              <section key={g.type} className="border-t border-rule">
                <h3 className="sticky top-0 border-b border-border bg-surface px-3 py-1 text-sm font-medium text-muted">
                  {entityTypeLabel[g.type]} · <span className="tnum">{formatNumber(g.changes.length)}</span>
                </h3>
                {shown.map((c) => (
                  <article key={c.entity.id} className="border-b border-border px-3 py-2">
                    <h4 className="mb-1 font-medium break-words">
                      <RefName r={c.entity} />
                    </h4>
                    <LogChangeView change={c} />
                  </article>
                ))}
              </section>
            );
          })
        )}
        {op && op.changes.length > limit && (
          <div className="px-3 py-2">
            <Button onPress={() => setLimit((x) => x + PAGE)}>
              Показать ещё (осталось {formatNumber(op.changes.length - limit)})
            </Button>
          </div>
        )}
      </div>
    </Panel>
  );
}
