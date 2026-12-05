// Карточка объекта: каждое поле сохраняется само. Пока для запроса чего-то не хватает
// (сменили вид группы со студенческой на аспирантскую), изменения копятся и уходят все вместе.
import { useState } from 'react';
import { useUpdateCatalog, type CatalogEntity } from '@/api/queries/catalog';
import type { CatalogKind } from '@/api/queries/keys';
import { Field } from '@/ui/fields';
import { FieldControl } from './FieldControl';
import { fieldError, specs, toRequest, valuesOf, type FieldDef, type Value, type Values } from './spec';

export function EditForm({
  kind,
  item,
  track,
}: {
  kind: CatalogKind;
  item: CatalogEntity;
  track: <T>(fn: () => Promise<T>) => Promise<T>;
}) {
  const spec = specs[kind];
  const update = useUpdateCatalog(kind, item.id);
  /** Изменения, которых ещё нет на сервере */
  const [pending, setPending] = useState<Values>({});
  const [errors, setErrors] = useState<Record<string, string>>({});

  const server = valuesOf(item);
  const values = { ...server, ...pending };
  const fields = spec.fields(values);
  const missing = fields.filter((f) => fieldError(f, values[f.key]));

  const commit = (f: FieldDef, v: Value): Promise<unknown> => {
    const error = fieldError(f, v);
    setErrors((e) => ({ ...e, [f.key]: error ?? '' }));
    if (error) return Promise.reject(new Error(error));

    const patch = { ...pending, [f.key]: v };
    const next = { ...server, ...patch };
    if (!toRequest(spec, next)) {
      setPending(patch);
      return Promise.resolve();
    }
    // вернули всё как было — отправлять нечего
    if (JSON.stringify(toRequest(spec, next)) === JSON.stringify(toRequest(spec, server))) {
      setPending({});
      return Promise.resolve();
    }
    // выбранное в списке остаётся на виду, пока идёт сохранение и если оно не удалось
    if (f.type === 'ref' || f.type === 'enum') setPending(patch);
    return track(async () => {
      await update.mutateAsync((current) => {
        const body = toRequest(spec, { ...valuesOf(current), ...patch });
        if (!body) throw new Error('заполнены не все поля');
        return body;
      });
      setPending((p) => Object.fromEntries(Object.entries(p).filter(([k, x]) => patch[k] !== x)));
    });
  };

  return (
    <div className="flex flex-col gap-3">
      {item.deletedAt && <div className="text-muted">Объект удалён. Правка его не восстанавливает.</div>}
      {Object.keys(pending).length > 0 && missing.length > 0 && (
        <div role="status" className="border-l-3 border-warn pl-2">
          Пока не сохранено. Заполните: {missing.map((f) => f.label).join(', ')}.
        </div>
      )}
      {fields.map((f) => (
        <Field key={f.key} label={f.label} hint={f.hint} error={errors[f.key] || undefined}>
          <FieldControl
            field={f}
            mode="auto"
            value={values[f.key] ?? null}
            invalid={!!errors[f.key]}
            onChange={(v) => commit(f, v)}
          />
        </Field>
      ))}
      {kind === 'groups' && 'displayName' in item && (
        <div className="border-t border-border pt-2 text-sm text-muted">Название группы составляет сервер: {item.displayName}</div>
      )}
    </div>
  );
}
