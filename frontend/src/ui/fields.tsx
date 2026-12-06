// Поля ввода. Автосохраняемые (Auto*) сохраняются на blur и Enter, Esc возвращает серверное значение,
// при ошибке введённое остаётся в поле. Обычные — для форм создания.
import { useId, useRef, useState, type InputHTMLAttributes, type ReactNode } from 'react';
import {
  Checkbox as RacCheckbox,
  ListBox,
  ListBoxItem,
  Popover,
  Select as RacSelect,
  SelectValue,
  Button as RacButton,
  type Key,
} from 'react-aria-components';
import { Check, ChevronDown, Minus, Search } from 'lucide-react';
import { useHotkeys } from 'react-hotkeys-hook';
import { cx } from '@/lib/cx';
import { focusGrid } from './focus';
import { globalHotkey } from './hotkeys';
import { Icon } from './Icon';

export const inputClass =
  'h-8 min-w-0 rounded-sm border border-border bg-surface px-2 text-base text-text outline-none ' +
  'focus:outline-2 focus:outline-focus data-[invalid]:border-warn disabled:opacity-40';

/** Подпись поля: сверху (формы) или слева (плотные панели) */
export function Field({
  label,
  children,
  side,
  hint,
  error,
  className,
  htmlFor,
}: {
  label: ReactNode;
  children: ReactNode;
  side?: boolean;
  hint?: ReactNode;
  error?: ReactNode;
  className?: string;
  htmlFor?: string;
}) {
  return (
    <div className={cx(side ? 'flex items-center gap-2' : 'flex flex-col gap-1', className)}>
      <label htmlFor={htmlFor} className={cx('text-sm font-medium text-muted', side && 'shrink-0')}>
        {label}
      </label>
      {children}
      {hint && !error && <div className="text-sm text-muted">{hint}</div>}
      {error && (
        <div role="alert" className="text-sm">
          <span className="mr-1 rounded-xs bg-warn px-1 text-on-warn">!</span>
          {error}
        </div>
      )}
    </div>
  );
}

/** Значение с сервера + черновик пользователя: черновик сбрасывается, когда сервер прислал новое значение */
function useDraft<T>(server: T) {
  const [draft, setDraft] = useState(server);
  const [base, setBase] = useState(server);
  if (!Object.is(base, server)) {
    setBase(server);
    setDraft(server);
  }
  return [draft, setDraft] as const;
}

type AutoProps<T> = {
  value: T;
  /** Сохранение; отклонённый промис оставляет введённое значение и подсвечивает поле */
  onCommit: (v: T) => Promise<unknown> | void;
  label?: string;
  className?: string;
  placeholder?: string;
  disabled?: boolean;
  id?: string;
} & Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange' | 'defaultValue'>;

function useAutoInput<T>(value: T, onCommit: AutoProps<T>['onCommit'], parse: (s: string) => T | undefined, show: (v: T) => string) {
  const [draft, setDraft] = useDraft(show(value));
  const [failed, setFailed] = useState(false);
  const skipBlur = useRef(false);

  const commit = () => {
    const parsed = parse(draft);
    if (parsed === undefined) {
      setFailed(true);
      return;
    }
    if (Object.is(parsed, value) || show(parsed) === show(value)) {
      setDraft(show(value));
      setFailed(false);
      return;
    }
    const p = onCommit(parsed);
    if (p) p.then(() => setFailed(false), () => setFailed(true));
  };

  return {
    value: draft,
    'data-invalid': failed || undefined,
    onChange: (e: React.ChangeEvent<HTMLInputElement>) => setDraft(e.target.value),
    onBlur: () => {
      if (skipBlur.current) {
        skipBlur.current = false;
        return;
      }
      commit();
    },
    onKeyDown: (e: React.KeyboardEvent<HTMLInputElement>) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        commit();
      } else if (e.key === 'Escape') {
        if (draft !== show(value)) e.stopPropagation();
        setDraft(show(value));
        setFailed(false);
      }
    },
  };
}

/** Текстовое поле с автосохранением */
export function AutoTextField({ value, onCommit, label, className, ...rest }: AutoProps<string>) {
  const p = useAutoInput(value, onCommit, (s) => s, (v) => v);
  return <input {...rest} aria-label={label} className={cx(inputClass, className)} {...p} />;
}

/** Числовое поле с автосохранением. `nullable` — пустое поле значит null */
export function AutoNumberField({
  value,
  onCommit,
  label,
  className,
  nullable,
  min = 0,
  ...rest
}: AutoProps<number | null> & { nullable?: boolean; min?: number }) {
  const p = useAutoInput<number | null>(value, onCommit, (s) => parseNumber(s, { nullable, min }), showNumber);
  return <input {...rest} inputMode="decimal" aria-label={label} className={cx(inputClass, 'tnum text-right', className)} {...p} />;
}

export function parseNumber(s: string, { nullable, min }: { nullable?: boolean; min?: number } = {}): number | null | undefined {
  const t = s.replace(/\s/g, '').replace(',', '.');
  if (t === '') return nullable ? null : undefined;
  const n = Number(t);
  if (!Number.isFinite(n)) return undefined;
  if (min !== undefined && n < min) return undefined;
  return n;
}

const showNumber = (v: number | null) => (v === null ? '' : String(v).replace('.', ','));

/** Обычное текстовое поле (формы) */
export function TextInput({
  value,
  onChange,
  className,
  invalid,
  ...rest
}: { value: string; onChange: (v: string) => void; invalid?: boolean } & Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'>) {
  return (
    <input
      {...rest}
      value={value}
      data-invalid={invalid || undefined}
      onChange={(e) => onChange(e.target.value)}
      className={cx(inputClass, className)}
    />
  );
}

/** Обычное числовое поле (формы): хранит текст, наружу отдаёт число или null, если не разобралось */
export function NumberInput({
  value,
  onChange,
  className,
  invalid,
  min = 0,
  ...rest
}: {
  value: number | null;
  onChange: (v: number | null) => void;
  invalid?: boolean;
  min?: number;
} & Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange' | 'min'>) {
  const [text, setText] = useDraft(showNumber(value));
  return (
    <input
      {...rest}
      inputMode="decimal"
      value={text}
      data-invalid={invalid || undefined}
      onChange={(e) => {
        setText(e.target.value);
        const n = parseNumber(e.target.value, { min });
        onChange(n === undefined ? null : n);
      }}
      className={cx(inputClass, 'tnum text-right', className)}
    />
  );
}

/** Чекбокс (React Aria). Сохраняется сразу при изменении — onChange */
export function Checkbox({
  isSelected,
  isIndeterminate,
  onChange,
  children,
  isDisabled,
  className,
  'aria-label': ariaLabel,
}: {
  isSelected: boolean;
  isIndeterminate?: boolean;
  onChange: (v: boolean) => void;
  children?: ReactNode;
  isDisabled?: boolean;
  className?: string;
  'aria-label'?: string;
}) {
  return (
    <RacCheckbox
      isSelected={isSelected}
      isIndeterminate={isIndeterminate}
      onChange={onChange}
      isDisabled={isDisabled}
      aria-label={ariaLabel}
      className={cx('group inline-flex cursor-default items-center gap-1.5 text-base outline-none data-[disabled]:opacity-40', className)}
    >
      {({ isSelected: sel, isIndeterminate: ind }) => (
        <>
          <span
            className={cx(
              'flex h-4 w-4 shrink-0 items-center justify-center rounded-xs border',
              sel || ind ? 'border-primary bg-primary text-on-primary' : 'border-muted bg-bg',
              'group-data-[focus-visible]:outline-2 group-data-[focus-visible]:outline-focus group-data-[hovered]:border-hover',
            )}
          >
            {ind ? <Icon as={Minus} size={12} /> : sel ? <Icon as={Check} size={12} /> : null}
          </span>
          {children}
        </>
      )}
    </RacCheckbox>
  );
}

export type Option<K extends Key = string> = { id: K; label: string; description?: string };

/** Выбор из списка (React Aria Select). Сохраняется сразу при изменении */
export function Select<K extends Key>({
  value,
  onChange,
  options,
  label,
  className,
  placeholder = 'Выберите',
  isDisabled,
}: {
  value: K | null;
  onChange: (v: K) => void;
  options: Option<K>[];
  label: string;
  className?: string;
  placeholder?: string;
  isDisabled?: boolean;
}) {
  return (
    <RacSelect
      aria-label={label}
      selectedKey={value}
      onSelectionChange={(k) => k !== null && onChange(k as K)}
      isDisabled={isDisabled}
      placeholder={placeholder}
      className={cx('min-w-0', className)}
    >
      <RacButton className={cx(inputClass, 'flex w-full items-center gap-1 text-left data-[focus-visible]:outline-2 data-[focus-visible]:outline-focus')}>
        <SelectValue className="min-w-0 flex-1 truncate data-[placeholder]:text-muted">
          {({ selectedText, isPlaceholder, defaultChildren }) => (isPlaceholder ? defaultChildren : selectedText)}
        </SelectValue>
        <Icon as={ChevronDown} className="shrink-0 text-muted" />
      </RacButton>
      <Popover className="min-w-(--trigger-width) rounded-sm border border-border bg-bg">
        <ListBox className="scroll-y max-h-72 py-1 outline-none">
          {options.map((o) => (
            <ListBoxItem key={String(o.id)} id={o.id} textValue={o.label} className={listItemClass}>
              {o.label}
              {o.description && <span className="ml-2 text-sm text-muted">{o.description}</span>}
            </ListBoxItem>
          ))}
        </ListBox>
      </Popover>
    </RacSelect>
  );
}

export const listItemClass =
  'flex h-8 cursor-default items-center px-2 text-base outline-none data-[focused]:bg-hover data-[focused]:text-on-hover ' +
  'data-[selected]:font-medium';

/** Поиск экрана. `/` ставит в него фокус (hotkey), Esc очищает поле, а в пустом поле возвращает в таблицу */
export function SearchInput({
  value,
  onChange,
  placeholder = 'Поиск',
  className,
  hotkey = true,
  label = 'Поиск',
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  className?: string;
  hotkey?: boolean;
  label?: string;
}) {
  const ref = useRef<HTMLInputElement>(null);
  const id = useId();
  useHotkeys(
    'slash',
    () => {
      ref.current?.focus();
      ref.current?.select();
    },
    { ...globalHotkey, enabled: hotkey },
  );
  /** Esc в пустом поиске: в таблицу своей панели */
  const leave = () => {
    const grid = ref.current?.closest('section, aside')?.querySelector<HTMLElement>('[role=grid]');
    if (grid) grid.focus();
    else if (!focusGrid()) ref.current?.blur();
  };
  return (
    <div className={cx('relative min-w-0', className)}>
      <Icon as={Search} className="pointer-events-none absolute top-2 left-2 text-muted" />
      <input
        ref={ref}
        id={id}
        type="search"
        aria-label={label}
        value={value}
        placeholder={hotkey ? `${placeholder}  /` : placeholder}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && value) {
            e.stopPropagation();
            onChange('');
          } else if (e.key === 'Escape') {
            leave();
          }
        }}
        className={cx(inputClass, 'w-full pl-7 [&::-webkit-search-cancel-button]:hidden')}
      />
    </div>
  );
}
