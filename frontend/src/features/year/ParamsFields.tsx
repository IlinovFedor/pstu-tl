// Параметры года с автосохранением: общие для экрана «Год» и формы на «Годах».
import { useState } from 'react';
import { useUpdateYear } from '@/api/queries/year';
import type { YearResponse } from '@/api/types';
import { AutoNumberField, Field } from '@/ui/fields';
import type { useSaveStatus } from '@/ui/save';
import { yearParams } from './view';

export function ParamsFields({ year, track }: { year: YearResponse; track: ReturnType<typeof useSaveStatus>['track'] }) {
  const update = useUpdateYear(year.id);
  const [notInteger, setNotInteger] = useState<string | null>(null);

  return (
    <div className="flex flex-col gap-3">
      {yearParams.map((p) => (
        <Field key={p.key} label={p.label} hint={p.hint} error={notInteger === p.key ? 'Нужно целое число' : undefined}>
          <AutoNumberField
            label={p.label}
            className="w-32"
            value={year[p.key]}
            onCommit={(v) => {
              if (v === null || !Number.isInteger(v)) {
                setNotInteger(p.key);
                return Promise.reject(new Error('not integer'));
              }
              setNotInteger(null);
              return track(() => update.mutateAsync({ [p.key]: v }));
            }}
          />
        </Field>
      ))}
    </div>
  );
}
