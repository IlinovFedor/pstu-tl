import type { LogChange, LogEntityType, LogSet, LogSetKind } from '@/api/types';
import { formatDateTime, timeFromUuidV7 } from '@/lib/format';
import { entityTypeLabel, logSetKindLabel } from '@/lib/labels';

/** Время операции — из UUIDv7 */
export const logTime = (id: string) => formatDateTime(timeFromUuidV7(id));

export const logKinds = Object.keys(logSetKindLabel) as LogSetKind[];

const entityOrder = Object.keys(entityTypeLabel) as LogEntityType[];

/** Изменения по типам сущностей (в порядке enum), внутри типа — по имени. Файл импорта — первым */
export function groupChanges(changes: LogSet['changes']): { type: LogEntityType; changes: LogChange[] }[] {
  return ['fileImport' as const, ...entityOrder.filter((t) => t !== 'fileImport')].flatMap((type) => {
    const list = changes.filter((c) => c.entityType === type).sort((a, b) => a.entity.name.localeCompare(b.entity.name, 'ru'));
    return list.length ? [{ type, changes: list }] : [];
  });
}
