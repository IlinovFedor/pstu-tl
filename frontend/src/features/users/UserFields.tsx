// Поля роли, кафедры и ставки — общие для создания и правки.
import type { ReactNode } from 'react';
import { useCatalog } from '@/api/queries/common';
import { formatWage } from '@/lib/format';
import { EntityCombo } from '@/ui/EntityCombo';
import { Field, Select } from '@/ui/fields';
import { isTeacherRole, needsDepartment, roleOptions, wages, type Draft, type DraftKey } from './form';

export function RoleFields({
  values,
  errors,
  currentRole,
  onChange,
}: {
  values: Draft;
  errors: Partial<Record<DraftKey, ReactNode>>;
  /** Роль на сервере: admin остаётся в списке только у admin */
  currentRole: Draft['role'];
  onChange: (patch: Partial<Draft>) => void;
}) {
  const departments = useCatalog('departments', true);
  const items = (departments.data ?? [])
    .filter((d) => !d.deletedAt || d.id === values.departmentId)
    .map((d) => ({ id: d.id, name: d.name, deleted: !!d.deletedAt }));
  return (
    <>
      <Field label="Роль" error={errors.role}>
        <Select label="Роль" value={values.role} options={roleOptions(currentRole)} onChange={(role) => onChange({ role })} />
      </Field>
      {needsDepartment(values.role) && (
        <Field label="Кафедра" error={errors.departmentId}>
          {/* комбобокс берёт список один раз, поэтому монтируется заново, когда справочник загрузился */}
          <EntityCombo
            key={departments.data ? 'ready' : 'loading'}
            label="Кафедра"
            items={items}
            value={values.departmentId}
            isInvalid={!!errors.departmentId}
            onChange={(departmentId) => departmentId && onChange({ departmentId })}
          />
        </Field>
      )}
      {isTeacherRole(values.role) && (
        <Field label="Ставка" error={errors.wage}>
          <Select
            label="Ставка"
            value={values.wage}
            options={wages.map((w) => ({ id: w, label: formatWage(w) }))}
            onChange={(wage) => onChange({ wage })}
          />
        </Field>
      )}
    </>
  );
}
