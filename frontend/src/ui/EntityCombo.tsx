// Комбобокс сущности справочника или пользователя (React Aria ComboBox).
// Поиск по подстроке без учёта регистра, удалённые помечены, выбор с клавиатуры. Сохраняется сразу при выборе.
import { forwardRef } from 'react';
import { ComboBox, Input, ListBox, ListBoxItem, Popover, Button as RacButton, useFilter } from 'react-aria-components';
import { ChevronDown } from 'lucide-react';
import { cx } from '@/lib/cx';
import { Icon } from './Icon';
import { inputClass, listItemClass } from './fields';

export type ComboItem = { id: string; name: string; deleted?: boolean; description?: string };

export const EntityCombo = forwardRef<
  HTMLInputElement,
  {
    items: ComboItem[];
    value: string | null;
    onChange: (id: string | null) => void;
    label: string;
    placeholder?: string;
    className?: string;
    isDisabled?: boolean;
    autoFocus?: boolean;
    /** Не показывать в списке эти id (например, уже назначенных преподавателей) */
    exclude?: string[];
    isInvalid?: boolean;
  }
>(function EntityCombo({ items, value, onChange, label, placeholder, className, isDisabled, autoFocus, exclude, isInvalid }, ref) {
  const { contains } = useFilter({ sensitivity: 'base' });
  const list = exclude?.length ? items.filter((i) => i.id === value || !exclude.includes(i.id)) : items;
  return (
    <ComboBox
      aria-label={label}
      defaultItems={list}
      selectedKey={value}
      onSelectionChange={(k) => onChange(k === null ? null : String(k))}
      defaultFilter={contains}
      menuTrigger="focus"
      isDisabled={isDisabled}
      isInvalid={isInvalid}
      className={cx('group relative min-w-0', className)}
    >
      <Input ref={ref} autoFocus={autoFocus} onFocus={(e) => e.currentTarget.select()} placeholder={placeholder} className={cx(inputClass, 'w-full pr-7')} />
      <RacButton className="absolute top-0 right-0 flex h-8 w-7 items-center justify-center text-muted outline-none" excludeFromTabOrder>
        <Icon as={ChevronDown} />
      </RacButton>
      <Popover className="min-w-(--trigger-width) rounded-sm border border-border bg-bg">
        <ListBox className="scroll-y max-h-72 py-1 outline-none" renderEmptyState={() => <div className="px-2 py-1.5 text-muted">Ничего не найдено</div>}>
          {(item: ComboItem) => (
            <ListBoxItem id={item.id} textValue={item.name} className={listItemClass}>
              <span className={cx('truncate', item.deleted && 'text-muted line-through')}>{item.name}</span>
              {item.description && <span className="ml-2 shrink-0 text-sm text-muted">{item.description}</span>}
              {item.deleted && <span className="ml-2 shrink-0 text-sm text-muted">удалён</span>}
            </ListBoxItem>
          )}
        </ListBox>
      </Popover>
    </ComboBox>
  );
});
