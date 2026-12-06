// Комбобокс с несколькими значениями: выбирается преподаватель, в API уходит его фамилия.
import { useState } from 'react';
import { Button as RacButton, ComboBox, Input, ListBox, ListBoxItem, Popover, useFilter } from 'react-aria-components';
import { ChevronDown, X } from 'lucide-react';
import type { ComboItem } from '@/ui/EntityCombo';
import { cx } from '@/lib/cx';
import { inputClass, listItemClass } from '@/ui/fields';
import { Icon } from '@/ui/Icon';

export const surname = (name: string) => name.split(' ')[0];

export function SurnamePicker({
  label,
  teachers,
  value,
  onChange,
  placeholder,
}: {
  label: string;
  /** Преподаватели состава года */
  teachers: ComboItem[];
  /** Фамилии */
  value: string[];
  onChange: (v: string[]) => void;
  placeholder: string;
}) {
  const { contains } = useFilter({ sensitivity: 'base' });
  const [text, setText] = useState('');
  const items = teachers.filter((t) => !value.includes(surname(t.name)) && contains(t.name, text));

  return (
    <div className="flex flex-col gap-1">
      <span className="text-sm font-medium text-muted">{label}</span>
      <ComboBox
        aria-label={label}
        items={items}
        inputValue={text}
        onInputChange={setText}
        selectedKey={null}
        onSelectionChange={(k) => {
          const t = teachers.find((x) => x.id === k);
          if (!t) return;
          onChange([...value, surname(t.name)]);
          setText('');
        }}
        menuTrigger="focus"
        allowsEmptyCollection
        className="relative"
      >
        <Input placeholder={placeholder} className={cx(inputClass, 'w-full pr-7')} />
        <RacButton className="absolute top-0 right-0 flex h-8 w-7 items-center justify-center text-muted outline-none" excludeFromTabOrder>
          <Icon as={ChevronDown} />
        </RacButton>
        <Popover className="min-w-(--trigger-width) rounded-sm border border-border bg-bg">
          <ListBox className="scroll-y max-h-60 py-1 outline-none" renderEmptyState={() => <div className="px-2 py-1.5 text-muted">Ничего не найдено</div>}>
            {(t: ComboItem) => (
              <ListBoxItem id={t.id} textValue={t.name} className={listItemClass}>
                <span className={cx('truncate', t.deleted && 'text-muted line-through')}>{t.name}</span>
                {t.deleted && <span className="ml-2 shrink-0 text-sm text-muted">удалён</span>}
              </ListBoxItem>
            )}
          </ListBox>
        </Popover>
      </ComboBox>
      {value.length > 0 && (
        <ul className="scroll-y flex max-h-14 flex-wrap gap-1" aria-label={`${label}: выбрано`}>
          {value.map((s) => (
            <li key={s}>
              <button
                type="button"
                aria-label={`Убрать ${s}`}
                onClick={() => onChange(value.filter((x) => x !== s))}
                className="flex h-6 items-center gap-1 rounded-xs border border-border px-1.5 text-sm hover:bg-hover hover:text-on-hover"
              >
                {s}
                <Icon as={X} size={12} />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
