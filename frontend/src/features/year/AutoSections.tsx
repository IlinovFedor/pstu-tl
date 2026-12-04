// Автозаполнение и автоудаление: выбор преподавателей, подтверждение с перечислением, итог операции.
import { useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useTeachers } from '@/api/queries/common';
import { useYearTeachers } from '@/api/queries/teachers';
import { useAutofill, useAutoremove } from '@/api/queries/year';
import type { LogSet, YearResponse } from '@/api/types';
import { formatHours, formatYearName, plural } from '@/lib/format';
import { Button } from '@/ui/Button';
import { useConfirm } from '@/ui/ConfirmDialog';
import { ErrorState, FormError } from '@/ui/DataState';
import type { ComboItem } from '@/ui/EntityCombo';
import { Checkbox, Field, Select } from '@/ui/fields';
import { Panel } from '@/ui/Panel';
import { TeacherPicker } from './TeacherPicker';
import { otherYears, previousYear } from './view';

function useTeacherItems() {
  const teachers = useTeachers();
  const items = useMemo<ComboItem[]>(
    () => (teachers.data ?? []).map((t) => ({ id: t.id, name: t.name, deleted: !!t.deletedAt })),
    [teachers.data],
  );
  return { items, error: teachers.error, refetch: teachers.refetch };
}

const names = (items: ComboItem[], ids: string[]) => ids.map((id) => items.find((i) => i.id === id)?.name ?? '?');

/** Итог операции: 200 — ссылка на операцию в журнале, 204 — «Менять нечего» */
function Result({ yearId, logSet }: { yearId: string; logSet: LogSet | undefined }) {
  if (!logSet) return <div role="status">Менять нечего</div>;
  const n = logSet.changes.length;
  return (
    <div role="status">
      Изменено: {n} {plural(n, 'запись', 'записи', 'записей')}.{' '}
      <Link to="/years/$yearId/log" params={{ yearId }} search={{ op: logSet.id }} className="text-accent hover:text-hover">
        Открыть в журнале
      </Link>
    </div>
  );
}

export function AutofillSection({ year, years }: { year: YearResponse; years: YearResponse[] }) {
  const { items, error, refetch } = useTeacherItems();
  const autofill = useAutofill(year.id);
  const confirm = useConfirm();
  const [source, setSource] = useState<string | null>(() => previousYear(years, year.id));
  const [all, setAll] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);

  const sources = otherYears(years, year.id);
  const sourceYear = sources.find((y) => y.id === source);
  const ready = !!sourceYear && (all || picked.length > 0);

  const run = async () => {
    if (!sourceYear || !ready) return;
    const ok = await confirm({
      title: 'Автозаполнить нагрузку',
      text: (
        <>
          Перенести назначения {all ? 'всех преподавателей' : `преподавателей (${picked.length}): ${names(items, picked).join(', ')}`}{' '}
          из года {formatYearName(sourceYear.name)} в записи года {formatYearName(year.name)}. У записей меняются только
          назначения. Откатить операцию можно из журнала.
        </>
      ),
      action: 'Заполнить',
    });
    if (ok) autofill.mutate({ sourceYearId: sourceYear.id, teacherIds: all ? undefined : picked });
  };

  return (
    <Panel aria-label="Автозаполнение" title="Автозаполнение" className="flex-1 border-l border-l-border" bodyClassName="scroll-y px-3 pb-3">
      <div className="flex flex-col gap-3">
        <p className="text-muted">Переносит назначения преподавателей из записей другого года в записи этого года одной операцией.</p>
        {error != null && <ErrorState error={error} onRetry={() => void refetch()} />}
        <Field label="Год-источник" hint={sources.length ? undefined : 'Других годов нет'}>
          <Select
            label="Год-источник"
            className="w-32"
            value={sourceYear?.id ?? null}
            onChange={(v) => {
              setSource(v);
              autofill.reset();
            }}
            isDisabled={!sources.length}
            options={sources.map((y) => ({ id: y.id, label: formatYearName(y.name) }))}
          />
        </Field>
        <div className="flex flex-col gap-2">
          <span className="text-sm font-medium text-muted">Преподаватели</span>
          <Checkbox
            isSelected={all}
            onChange={(v) => {
              setAll(v);
              autofill.reset();
            }}
          >
            Все преподаватели
          </Checkbox>
          <TeacherPicker
            label="Преподаватели для автозаполнения"
            items={items}
            value={picked}
            isDisabled={all}
            onChange={(v) => {
              setPicked(v);
              autofill.reset();
            }}
          />
        </div>
        <div>
          <Button variant="primary" isDisabled={!ready || autofill.isPending} onPress={() => void run()}>
            {autofill.isPending ? 'Заполняется…' : 'Заполнить'}
          </Button>
        </div>
        <FormError error={autofill.error} />
        {autofill.isSuccess && <Result yearId={year.id} logSet={autofill.data} />}
      </div>
    </Panel>
  );
}

export function AutoremoveSection({ year }: { year: YearResponse }) {
  const { items } = useTeacherItems();
  const sheet = useYearTeachers(year.id);
  const autoremove = useAutoremove(year.id);
  const confirm = useConfirm();
  const [picked, setPicked] = useState<string[]>([]);

  // часы выбранных в этом году — объём операции для подтверждения
  const rows = sheet.data?.summaryTeachers.filter((t) => picked.includes(t.id));
  const hours = rows?.reduce(
    (s, t) =>
      s +
      t.fullTimeHoursTerm1 +
      t.fullTimeHoursTerm2 +
      t.postgraduateHoursTerm1 +
      t.postgraduateHoursTerm2 +
      t.partTimeHoursTerm1 +
      t.partTimeHoursTerm2,
    0,
  );

  const run = async () => {
    const ok = await confirm({
      title: 'Удалить нагрузку преподавателей',
      text: (
        <>
          Убрать назначения преподавателей ({picked.length}): {names(items, picked).join(', ')} из всех записей года{' '}
          {formatYearName(year.name)}
          {hours !== undefined && <> (сейчас у них {formatHours(hours)})</>}. У записей меняются только назначения. Откатить
          операцию можно из журнала.
        </>
      ),
      action: 'Удалить нагрузку',
    });
    if (ok) autoremove.mutate(picked, { onSuccess: () => setPicked([]) });
  };

  return (
    <Panel aria-label="Автоудаление" title="Автоудаление" className="flex-1 border-l border-l-border" bodyClassName="scroll-y px-3 pb-3">
      <div className="flex flex-col gap-3">
        <p className="text-muted">Убирает назначения выбранных преподавателей из всех записей этого года одной операцией.</p>
        <div className="flex flex-col gap-2">
          <span className="text-sm font-medium text-muted">Преподаватели</span>
          <TeacherPicker
            label="Преподаватели для автоудаления"
            items={items}
            value={picked}
            onChange={(v) => {
              setPicked(v);
              autoremove.reset();
            }}
          />
          {picked.length > 0 && hours !== undefined && <span className="tnum text-sm text-muted">Сейчас у них {formatHours(hours)}</span>}
        </div>
        <div>
          <Button isDisabled={!picked.length || autoremove.isPending} onPress={() => void run()}>
            {autoremove.isPending ? 'Удаляется…' : 'Удалить нагрузку'}
          </Button>
        </div>
        <FormError error={autoremove.error} />
        {autoremove.isSuccess && <Result yearId={year.id} logSet={autoremove.data} />}
      </div>
    </Panel>
  );
}
