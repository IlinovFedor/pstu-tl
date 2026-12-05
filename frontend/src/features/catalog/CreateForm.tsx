import { useState, type FormEvent } from 'react';
import { useCreateCatalog } from '@/api/queries/catalog';
import type { CatalogKind } from '@/api/queries/keys';
import { Button } from '@/ui/Button';
import { FormError } from '@/ui/DataState';
import { Field } from '@/ui/fields';
import { FieldControl } from './FieldControl';
import { fieldError, specs, toRequest, type Values } from './spec';

export function CreateForm({
  kind,
  onCancel,
  onCreated,
}: {
  kind: CatalogKind;
  onCancel: () => void;
  onCreated: (id: string) => void;
}) {
  const spec = specs[kind];
  const create = useCreateCatalog(kind);
  const [values, setValues] = useState<Values>(spec.defaults ?? {});
  const [touched, setTouched] = useState(false);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    const body = toRequest(spec, values);
    if (body && !create.isPending) create.mutate(body, { onSuccess: (x) => onCreated(x.id) });
  };

  return (
    <form
      onSubmit={submit}
      // Esc в открытом списке комбобокса закрывает список, а не форму
      onKeyDown={(e) => e.key === 'Escape' && !e.defaultPrevented && (e.target as HTMLElement).ariaExpanded !== 'true' && onCancel()}
      className="flex flex-col gap-3"
    >
      <FormError error={create.error} />
      {spec.fields(values).map((f, i) => {
        const error = touched ? fieldError(f, values[f.key]) : null;
        return (
          <Field key={f.key} label={f.label} hint={f.hint} error={error ?? undefined}>
            <FieldControl
              field={f}
              mode="draft"
              autoFocus={i === 0 && f.type !== 'enum'}
              value={values[f.key] ?? null}
              invalid={!!error}
              onChange={(v) => setValues((s) => ({ ...s, [f.key]: v }))}
            />
          </Field>
        );
      })}
      <div className="flex gap-2">
        <Button type="submit" variant="primary" isDisabled={create.isPending}>
          Создать
        </Button>
        <Button onPress={onCancel}>Отмена</Button>
      </div>
    </form>
  );
}
