// Состав года: варианты должности для списков выбора.
import { jobLabel, jobs } from '@/lib/labels';

export const jobOptions = jobs.map((id) => ({ id, label: jobLabel[id] }));
