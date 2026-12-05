import type { LogSetKind } from '@/api/types';
import { logKinds } from './view';

export type LogSearch = {
  /** выбранная операция */
  op?: string;
  /** фильтры ленты */
  kind?: LogSetKind;
  author?: string;
};

export const validateLogSearch = (s: Record<string, unknown>): LogSearch => ({
  op: typeof s.op === 'string' && s.op ? s.op : undefined,
  kind: logKinds.find((k) => k === s.kind),
  author: typeof s.author === 'string' && s.author ? s.author : undefined,
});
