// Одно поле справочника: общий вид для формы создания (значение копится) и карточки (сохраняется сразу).
import { useCatalog } from '@/api/queries/common';
import type { CatalogKind } from '@/api/queries/keys';
import { EntityCombo } from '@/ui/EntityCombo';
import { AutoNumberField, AutoTextField, NumberInput, Select, TextInput } from '@/ui/fields';
import type { FieldDef, Value } from './spec';
import { entityName } from './spec';

type Props = {
  field: FieldDef;
  value: Value;
  invalid?: boolean;
  autoFocus?: boolean;
  /** auto — текст и числа фиксируются на blur и Enter; draft — на каждый ввод */
  mode: 'auto' | 'draft';
  onChange: (v: Value) => Promise<unknown> | void;
};

function RefControl({ field, kind, value, invalid, autoFocus, onChange }: Props & { kind: CatalogKind }) {
  const list = useCatalog(kind, true);
  // комбобокс монтируется с готовым списком, иначе не покажет имя выбранного
  if (!list.data) {
    return <div className="flex h-8 items-center text-muted">{list.error ? 'Список не загрузился' : 'Загрузка…'}</div>;
  }
  const items = list.data
    .map((x) => ({ id: x.id, name: entityName(x), deleted: !!x.deletedAt }))
    .sort((a, b) => Number(a.deleted) - Number(b.deleted) || a.name.localeCompare(b.name, 'ru'));
  return (
    <EntityCombo
      label={field.label}
      items={items}
      value={typeof value === 'string' ? value : null}
      onChange={(id) => id && id !== value && void onChange(id)?.catch(() => {})}
      isInvalid={invalid}
      autoFocus={autoFocus}
    />
  );
}

export function FieldControl(props: Props) {
  const { field, value, invalid, autoFocus, mode, onChange } = props;
  switch (field.type) {
    case 'ref':
      return <RefControl {...props} kind={field.ref} />;
    case 'enum':
      return (
        <Select
          label={field.label}
          className="w-32"
          value={typeof value === 'string' ? value : null}
          onChange={(v) => v !== value && void onChange(v)?.catch(() => {})}
          options={field.options.map((o) => ({ id: o, label: field.optionLabel?.[o] ?? o }))}
        />
      );
    case 'int': {
      const n = typeof value === 'number' ? value : null;
      return mode === 'auto' ? (
        <AutoNumberField label={field.label} className="w-32" nullable value={n} onCommit={onChange} />
      ) : (
        <NumberInput aria-label={field.label} className="w-32" value={n} onChange={onChange} invalid={invalid} autoFocus={autoFocus} />
      );
    }
    case 'text': {
      const s = typeof value === 'string' ? value : '';
      return mode === 'auto' ? (
        <AutoTextField label={field.label} value={s} onCommit={onChange} />
      ) : (
        <TextInput aria-label={field.label} value={s} onChange={onChange} invalid={invalid} autoFocus={autoFocus} />
      );
    }
  }
}
