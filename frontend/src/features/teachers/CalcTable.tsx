// Таблица калькуляций (Calculations): шапка в два уровня, имя закреплено слева, группы строк, итоги закреплены
// внизу. Локальная: общий DataTable не умеет двухуровневую шапку, строки-группы и подвал.
// Клавиатура как у DataTable: стрелки, PageUp/PageDown, Home/End, Enter, Esc.
import { Fragment, useEffect, useId, type KeyboardEvent, type ReactNode } from 'react';
import { cx } from '@/lib/cx';
import { formatHours, formatMoney, formatNumber, formatSigned, formatWage } from '@/lib/format';
import { jobLabel, jobShort } from '@/lib/labels';
import { Tag, WarnTag } from '@/ui/StatusBadge';
import { deviation, deviationHint, goneLabel, totalHours, type Calculations, type TeacherRow } from './view';

export type CalcGroup = { id: string; label?: string; rows: TeacherRow[] };
export type CalcSummary = { id: string; label: string; title?: string; calc: Calculations; kind?: 'incomplete' };

type HourKey = Exclude<keyof Calculations, 'calculatedWage' | 'extraWage' | 'partTimeCostYearly' | 'wageDiffHours'>;

const th = 'h-6 truncate border-b border-border px-2 text-sm font-medium text-muted';
const td = 'truncate border-b border-border px-2';
const num = cx(td, 'tnum text-right');
/** Начало группы колонок */
const edge = 'border-l';

export function CalcTable({
  label,
  groups,
  summaries,
  tolerance,
  activeId,
  onActiveChange,
  onOpen,
  onEscape,
  renderName,
}: {
  label: string;
  groups: CalcGroup[];
  summaries?: CalcSummary[];
  tolerance: number | undefined;
  activeId?: string | null;
  onActiveChange?: (id: string) => void;
  onOpen?: (id: string) => void;
  onEscape?: () => void;
  renderName: (r: TeacherRow) => ReactNode;
}) {
  const domId = useId();
  // строки различаются по id пользователя: он же в маршруте преподавателя
  const ids = groups.flatMap((g) => g.rows.map((r) => r.userId));
  const activeIndex = activeId ? ids.indexOf(activeId) : -1;
  const interactive = !!onActiveChange;

  useEffect(() => {
    if (activeId) document.getElementById(`${domId}-${activeId}`)?.scrollIntoView({ block: 'nearest' });
  }, [activeId, domId]);

  const setActive = (i: number) => {
    if (ids.length) onActiveChange?.(ids[Math.max(0, Math.min(ids.length - 1, i))]);
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.target !== e.currentTarget) return;
    if (e.key === 'ArrowDown') setActive(activeIndex < 0 ? 0 : activeIndex + 1);
    else if (e.key === 'ArrowUp') setActive(activeIndex < 0 ? 0 : activeIndex - 1);
    else if (e.key === 'PageDown') setActive(activeIndex + 10);
    else if (e.key === 'PageUp') setActive(activeIndex - 10);
    else if (e.key === 'Home') setActive(0);
    else if (e.key === 'End') setActive(ids.length - 1);
    else if (e.key === 'Enter' && activeIndex >= 0) onOpen?.(ids[activeIndex]);
    else if (e.key === 'Escape' && onEscape) onEscape();
    else return;
    e.preventDefault();
  };

  return (
    <div
      role={interactive ? 'grid' : undefined}
      aria-label={interactive ? label : undefined}
      aria-activedescendant={activeIndex >= 0 ? `${domId}-${ids[activeIndex]}` : undefined}
      tabIndex={interactive ? 0 : undefined}
      onKeyDown={interactive ? onKeyDown : undefined}
      className={cx(
        'overflow-auto outline-none focus-visible:outline-2 focus-visible:-outline-offset-2',
        interactive && 'h-full min-h-0',
      )}
    >
      <table aria-label={label} className="w-full min-w-[1272px] table-fixed border-separate border-spacing-0 text-base">
        <colgroup>
          <col />
          {/* ширины под самые длинные значения: итоги кафедры пятизначные и жирные */}
          {[64, 64, 64, 64, 64, 64, 64, 68, 88, 76, 224, 64, 64, 96].map((width, i) => (
            <col key={i} style={{ width }} />
          ))}
        </colgroup>
        <thead className="sticky top-0 z-20 bg-surface">
          <tr>
            <th rowSpan={2} className={cx(th, 'sticky left-0 bg-surface text-left')}>
              Преподаватель
            </th>
            <th rowSpan={2} className={cx(th, edge, 'text-right')} title="Все часы за год: очники, аспиранты (доп. входит в них) и заочники">
              Всего, ч
            </th>
            <th colSpan={2} className={cx(th, edge, 'text-center')} title="Часы очников, основная и доп.">
              Очники
            </th>
            <th colSpan={2} className={cx(th, edge, 'text-center')} title="Часы аспирантуры, основная и доп.">
              Аспиранты
            </th>
            <th colSpan={2} className={cx(th, edge, 'text-center')} title="Доп. нагрузка (входит в очников и аспирантов)">
              Доп
            </th>
            <th rowSpan={2} className={cx(th, edge, 'text-right')}>
              Ставка
            </th>
            <th rowSpan={2} className={cx(th, 'text-right')} title="Выработанная доля ставки по основным часам">
              Выработано
            </th>
            <th rowSpan={2} className={cx(th, 'text-right')} title="Доля ставки доп. нагрузки">
              Доля доп
            </th>
            <th rowSpan={2} className={cx(th, 'text-left')} title="Основные часы минус норма на ставку: + перегруз, − недобор">
              Отклонение, ч
            </th>
            <th colSpan={2} className={cx(th, edge, 'text-center')} title="Часы заочников">
              Заочники
            </th>
            <th rowSpan={2} className={cx(th, edge, 'text-right')} title="Начислено за заочников за год">
              ₽ за год
            </th>
          </tr>
          <tr>
            {['o', 'a', 'd', 'z'].map((g) => (
              <Fragment key={g}>
                <th className={cx(th, edge, 'text-right')} title="1 семестр">
                  1
                </th>
                <th className={cx(th, 'text-right')} title="2 семестр">
                  2
                </th>
              </Fragment>
            ))}
          </tr>
        </thead>
        {groups.map((g) => (
          <tbody key={g.id}>
            {g.label && (
              <tr>
                <th colSpan={15} className="h-7 border-b border-rule px-2 text-left text-xs font-medium tracking-wide text-muted uppercase">
                  <span className="sticky left-2">{g.label}</span>
                </th>
              </tr>
            )}
            {g.rows.map((r) => {
              const active = r.userId === activeId;
              const gone = goneLabel(r);
              return (
                <tr
                  key={r.userId}
                  id={`${domId}-${r.userId}`}
                  aria-selected={interactive ? active : undefined}
                  onClick={() => onActiveChange?.(r.userId)}
                  onDoubleClick={() => onOpen?.(r.userId)}
                  // отступы под закреплённые шапку и итоги при scrollIntoView
                  style={{ scrollMarginTop: 56, scrollMarginBottom: summaries ? 28 * summaries.length : 0 }}
                  className={cx('h-8 cursor-default', active ? 'bg-selected' : interactive && 'hover:bg-selected', gone && 'text-muted')}
                >
                  <td
                    className={cx(td, 'sticky left-0 z-10 bg-bg')}
                    title={`${r.user.name} · ${jobLabel[r.job]}${gone ? ` · ${gone.title}` : ''}`}
                  >
                    {active && <span aria-hidden className="absolute inset-0 bg-selected" />}
                    {active && <span aria-hidden className="absolute inset-y-0 left-0 w-[3px] bg-accent" />}
                    <span className="relative flex min-w-0 items-center gap-2">
                      <span className={cx('truncate', gone && 'line-through')}>{renderName(r)}</span>
                      <span className="shrink-0 text-sm text-muted">{jobShort[r.job]}</span>
                      {gone && (
                        <Tag tone="muted" title={gone.title}>
                          {gone.label}
                        </Tag>
                      )}
                    </span>
                  </td>
                  <Cells c={r} wage={r.wage} tolerance={tolerance} />
                </tr>
              );
            })}
          </tbody>
        ))}
        {summaries && (
          <tfoot className="sticky bottom-0 z-20 bg-surface">
            {summaries.map((s, i) => (
              <tr key={s.id} className={cx('h-7', s.id === 'overall' && 'font-bold')}>
                <th
                  scope="row"
                  title={s.title ?? s.label}
                  className={cx(td, 'sticky left-0 bg-surface text-left font-medium', i === 0 && 'border-t border-t-rule')}
                >
                  {s.label}
                </th>
                <Cells c={s.calc} summary={s.kind ?? 'total'} top={i === 0} />
              </tr>
            ))}
          </tfoot>
        )}
      </table>
    </div>
  );
}

function Cells({
  c,
  wage,
  tolerance,
  summary,
  top,
}: {
  c: Calculations;
  wage?: number | null;
  tolerance?: number;
  summary?: 'total' | 'incomplete';
  top?: boolean;
}) {
  const line = top && 'border-t border-t-rule';
  const dash = <span className="text-muted">—</span>;
  // у нераспределённых часов нет доп., отклонения и стоимости: они зависят от преподавателя
  const none = summary === 'incomplete';
  const hours = (k: HourKey, first?: boolean, empty?: boolean) => (
    <td className={cx(num, first && edge, line)}>
      {empty ? dash : <span className={cx(c[k] === 0 && 'text-muted')}>{formatNumber(c[k])}</span>}
    </td>
  );
  const dev = summary ? null : deviation(c, tolerance);
  const total = totalHours(c);
  return (
    <>
      <td className={cx(num, edge, line)}>
        <span className={cx(total === 0 && 'text-muted')}>{formatNumber(total)}</span>
      </td>
      {hours('fullTimeHoursTerm1', true)}
      {hours('fullTimeHoursTerm2')}
      {hours('postgraduateHoursTerm1', true)}
      {hours('postgraduateHoursTerm2')}
      {hours('extraHoursTerm1', true, none)}
      {hours('extraHoursTerm2', false, none)}
      <td className={cx(num, edge, line)}>{wage == null ? dash : formatWage(wage)}</td>
      <td className={cx(num, line)}>{formatWage(c.calculatedWage)}</td>
      <td className={cx(num, line)}>{none ? dash : formatWage(c.extraWage)}</td>
      <td className={cx(td, 'tnum', line)}>
        {none ? (
          dash
        ) : dev ? (
          <WarnTag
            title={
              dev === 'over'
                ? `Перегруз ${formatHours(c.wageDiffHours)}: лишнее нужно перевести в доп. нагрузку`
                : `Недобор ${formatHours(-c.wageDiffHours)}: доп. нагрузку нужно вернуть в основную`
            }
          >
            {formatSigned(c.wageDiffHours)} · {deviationHint[dev]}
          </WarnTag>
        ) : (
          formatSigned(c.wageDiffHours)
        )}
      </td>
      {hours('partTimeHoursTerm1', true)}
      {hours('partTimeHoursTerm2')}
      <td className={cx(num, edge, line)}>{none ? dash : formatMoney(c.partTimeCostYearly)}</td>
    </>
  );
}
