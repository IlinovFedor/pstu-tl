// Выбор нескольких преподавателей: комбобокс добавляет, метки убирают. Удалённые помечены.
import { useState } from 'react';
import { X } from 'lucide-react';
import { cx } from '@/lib/cx';
import { EntityCombo, type ComboItem } from '@/ui/EntityCombo';
import { Icon } from '@/ui/Icon';

export function TeacherPicker({
  label,
  items,
  value,
  onChange,
  isDisabled,
}: {
  label: string;
  items: ComboItem[];
  value: string[];
  onChange: (v: string[]) => void;
  isDisabled?: boolean;
}) {
  // новый key после выбора очищает комбобокс
  const [n, setN] = useState(0);
  return (
    <div className="flex flex-col gap-2">
      <EntityCombo
        key={n}
        label={label}
        placeholder="+ преподаватель…"
        items={items}
        exclude={value}
        value={null}
        isDisabled={isDisabled}
        onChange={(id) => {
          if (!id) return;
          onChange([...value, id]);
          setN((x) => x + 1);
        }}
      />
      {value.length > 0 && !isDisabled && (
        <ul className="scroll-y flex max-h-40 flex-wrap gap-1" aria-label={`${label}: выбрано`}>
          {value.map((id) => {
            const t = items.find((i) => i.id === id);
            return (
              <li key={id}>
                <button
                  type="button"
                  aria-label={`Убрать ${t?.name ?? id}`}
                  onClick={() => onChange(value.filter((x) => x !== id))}
                  className="flex h-7 items-center gap-1 rounded-xs border border-border px-1.5 text-sm hover:bg-hover hover:text-on-hover"
                >
                  <span className={cx(t?.deleted && 'line-through')}>{t?.name ?? '…'}</span>
                  {t?.deleted && <span>удалён</span>}
                  <Icon as={X} size={12} />
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
