// Таблица калькуляций (Calculations): шапка в два уровня, имя закреплено слева, группы строк, итоги закреплены
// внизу. Локальная: общий DataTable не умеет двухуровневую шапку, строки-группы и подвал.
// Клавиатура как у DataTable: стрелки, PageUp/PageDown, Home/End, Enter, Esc.
import { useEffect, useId, type KeyboardEvent, type ReactNode } from 'react';
import { cx } from '@/lib/cx';
import { formatHours, formatMoney, formatNumber, formatSigned, formatWageValue } from '@/lib/format';
import { jobLabel, jobShort } from '@/lib/labels';
import { Tag, WarnTag } from '@/ui/StatusBadge';
import { deviation, deviationHint, fullAndPostgrad, goneLabel, monthsPerYear, type Calculations, type TeacherRow } from './view';

export type CalcGroup = { id: string; label?: string; rows: TeacherRow[] };
export type CalcSummary = { id: string; label: string; title?: string; calc: Calculations; kind?: 'incomplete' };

const th = 'h-6 border-b border-border px-2 text-left text-sm font-medium text-muted';
const td = 'border-b border-border px-2 py-0.5';
const num = cx(td, 'tnum');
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
      <table aria-label={label} className="w-full border-separate border-spacing-0 text-base whitespace-nowrap">
        <thead className="sticky top-0 z-20 bg-surface">
          <tr>
            <th rowSpan={2} className={cx(th, 'sticky left-0 w-full bg-surface')}>
              Преподаватель
            </th>
            <th rowSpan={2} className={cx(th, edge)} title="Часы очников за год, под ними 1 сем + 2 сем; доп. входит">
              Очники
            </th>
            <th rowSpan={2} className={cx(th, edge)} title="Часы аспирантуры за год, под ними 1 сем + 2 сем; доп. входит">
              Аспиранты
            </th>
            <th colSpan={2} className={cx(th, edge)}>
              Очн + асп
            </th>
            <th colSpan={2} className={cx(th, edge)}>
              Ставка
            </th>
            <th rowSpan={2} className={cx(th, edge)} title="Основные часы минус норма на ставку: + перегруз, − недобор">
              Отклонение
            </th>
            <th rowSpan={2} className={cx(th, edge)} title="Часы заочников за год, под ними 1 сем + 2 сем">
              Заочники
            </th>
            <th colSpan={2} className={cx(th, edge)} title="Начислено за заочников">
              Заочники, ₽
            </th>
          </tr>
          <tr>
            <th className={cx(th, edge)} title="Часы очников и аспирантуры за год">
              Часы
            </th>
            <th className={th} title="Доп. нагрузка очников и аспирантуры за год, под ней 1 сем + 2 сем; входит в часы">
              В т. ч. доп
            </th>
            <th className={cx(th, edge)} title="Ставка по документам (состав года)">
              По док.
            </th>
            <th className={th} title="Выработанная доля ставки по всем часам очников и аспирантуры: основные и доп.">
              Выработано
            </th>
            <th className={cx(th, edge)}>За год</th>
            <th className={th} title="За год, делённое на 10 месяцев">
              В месяц
            </th>
          </tr>
        </thead>
        {groups.map((g) => (
          <tbody key={g.id}>
            {g.label && (
              <tr>
                <th colSpan={11} className="h-7 border-b border-rule px-2 text-left text-xs font-medium tracking-wide text-muted uppercase">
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
                  style={{ scrollMarginTop: 48, scrollMarginBottom: summaries ? 40 * summaries.length : 0 }}
                  className={cx('h-10 cursor-default', active ? 'bg-selected' : interactive && 'hover:bg-selected', gone && 'text-muted')}
                >
                  <td
                    className={cx(td, 'sticky left-0 z-10 bg-bg')}
                    title={`${r.user.name} · ${jobLabel[r.job]}${gone ? ` · ${gone.title}` : ''}`}
                  >
                    {active && <span aria-hidden className="absolute inset-0 bg-selected" />}
                    {active && <span aria-hidden className="absolute inset-y-0 left-0 w-[3px] bg-accent" />}
                    <span className="relative flex min-w-0 items-center gap-2">
                      <span className={cx(gone && 'line-through')}>{renderName(r)}</span>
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
              <tr key={s.id} className={cx('h-10', s.id === 'overall' && 'font-bold')}>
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
  const terms = (t1: number, t2: number) => (
    <td className={cx(num, edge, line)}>
      <Terms t1={t1} t2={t2} />
    </td>
  );
  const dev = summary ? null : deviation(c, tolerance);
  const cost = c.partTimeCostYearly;
  return (
    <>
      {terms(c.fullTimeHoursTerm1, c.fullTimeHoursTerm2)}
      {terms(c.postgraduateHoursTerm1, c.postgraduateHoursTerm2)}
      <td className={cx(num, edge, line)}>
        <Value n={fullAndPostgrad(c)} />
      </td>
      <td className={cx(num, line)}>{none ? dash : <Terms t1={c.extraHoursTerm1} t2={c.extraHoursTerm2} />}</td>
      <td className={cx(num, edge, line)}>{wage == null ? dash : formatWageValue(wage)}</td>
      <td className={cx(num, line)}>{formatWageValue(c.calculatedWage + c.extraWage, 3)}</td>
      <td className={cx(td, edge, 'tnum', line)}>
        {none ? (
          dash
        ) : dev ? (
          <WarnTag
            title={
              dev === 'over'
                ? `Перегруз ${formatHours(c.wageDiffHours)}: лишнее нужно перевести в доп. нагрузку`
                : `Недобор ${formatHours(-c.wageDiffHours)}: доп. нагрузку нужно перевести в основную`
            }
          >
            {formatSigned(c.wageDiffHours)} · {deviationHint[dev]}
          </WarnTag>
        ) : (
          formatSigned(c.wageDiffHours)
        )}
      </td>
      {terms(c.partTimeHoursTerm1, c.partTimeHoursTerm2)}
      <td className={cx(num, edge, line)}>{none ? dash : formatMoney(cost)}</td>
      <td className={cx(num, line)}>{none ? dash : formatMoney(cost / monthsPerYear)}</td>
    </>
  );
}

/** Число, ноль приглушён */
function Value({ n }: { n: number }) {
  return <span className={cx('font-medium', n === 0 && 'font-normal text-muted')}>{formatNumber(n)}</span>;
}

/** За год, под ним «76 + 356» по семестрам */
function Terms({ t1, t2 }: { t1: number; t2: number }) {
  return (
    <>
      <Value n={t1 + t2} />
      <div className="text-xs font-normal text-muted">
        {formatNumber(t1)} + {formatNumber(t2)}
      </div>
    </>
  );
}
