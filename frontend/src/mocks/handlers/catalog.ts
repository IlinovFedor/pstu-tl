// Мутации и история справочников. GET-списки — в handlers/common.ts.
import { http } from 'msw';
import type { LogChange, S } from '@/api/types';
import { addLogSet, change, clone, db, find, groupDisplayName, groupResponse, historyOf, ref, type DbGroup } from '../db';
import { API, apiError, json, latency, noContent, notFound } from '../http';
import { newId } from '../ids';

type Row = { id: string; deletedAt: string | null; [key: string]: unknown };

const kinds = {
  faculties: { entity: 'faculty', unknown: 'codeUnknownFaculty' },
  departments: { entity: 'department', unknown: 'codeUnknownDepartment' },
  buildings: { entity: 'building', unknown: 'codeUnknownBuilding' },
  classrooms: { entity: 'classroom', unknown: 'codeUnknownClassroom' },
  specializations: { entity: 'specialization', unknown: 'codeUnknownSpecialization' },
  groups: { entity: 'group', unknown: 'codeUnknownGroup' },
  disciplines: { entity: 'discipline', unknown: 'codeUnknownDiscipline' },
} as const;

type Kind = keyof typeof kinds;

const rows = (kind: Kind) => db[kind] as unknown as Row[];

const response = (kind: Kind, row: Row) => {
  if (kind === 'groups') return groupResponse(row as unknown as DbGroup);
  if (kind === 'classrooms') {
    const { buildingId, ...rest } = row;
    return { ...rest, building: ref(db.buildings, buildingId as string) };
  }
  return clone(row);
};

const data = ({ id: _id, ...rest }: Row) => clone(rest);

function log(kind: Kind, op: 'create' | 'update' | 'delete' | 'restore', row: Row, prev: unknown) {
  const name = kind === 'groups' ? groupDisplayName(row as unknown as S<'GroupData'>) : (row.name as string);
  const entity: LogChange['entityType'] = kinds[kind].entity;
  addLogSet(op, null, [change(entity, { id: row.id, name }, prev, data(row))]);
}

/** Имя хранится без пробелов по краям, пробелы внутри схлопнуты (описания *Base) */
const normalize = (body: Record<string, unknown>) =>
  typeof body.name === 'string' ? { ...body, name: body.name.trim().replace(/\s+/g, ' ') } : body;

const badBuilding = (kind: Kind, body: Record<string, unknown>) =>
  kind === 'classrooms' && !find(db.buildings, body.buildingId as string);

export const handlers = (Object.keys(kinds) as Kind[]).flatMap((kind) => {
  const one = `${API}/${kind}/:id`;
  const missing = () => notFound(kinds[kind].unknown);

  const toggle = (id: string, deletedAt: string | null) => {
    const row = find(rows(kind), id);
    if (!row) return null;
    const prev = data(row);
    row.deletedAt = deletedAt;
    log(kind, deletedAt ? 'delete' : 'restore', row, prev);
    return row;
  };

  return [
    http.post(`${API}/${kind}`, async ({ request }) => {
      await latency();
      const body = normalize((await request.json()) as Record<string, unknown>);
      if (badBuilding(kind, body)) return apiError(404, 'codeUnknownBuilding');
      const row: Row = { ...body, id: newId(), deletedAt: null };
      rows(kind).push(row);
      log(kind, 'create', row, null);
      return json(response(kind, row), 201);
    }),
    http.put(one, async ({ params, request }) => {
      await latency();
      const list = rows(kind);
      const i = list.findIndex((x) => x.id === params.id);
      if (i < 0) return missing();
      const body = normalize((await request.json()) as Record<string, unknown>);
      if (badBuilding(kind, body)) return apiError(404, 'codeUnknownBuilding');
      const prev = data(list[i]);
      // тело заменяет состояние целиком: у группы может смениться набор полей
      list[i] = { ...body, id: list[i].id, deletedAt: list[i].deletedAt };
      log(kind, 'update', list[i], prev);
      return json(response(kind, list[i]));
    }),
    http.delete(one, async ({ params }) => {
      await latency();
      return toggle(params.id as string, new Date().toISOString()) ? noContent() : missing();
    }),
    http.post(`${one}/restore`, async ({ params }) => {
      await latency();
      const row = toggle(params.id as string, null);
      return row ? json(response(kind, row)) : missing();
    }),
    http.get(`${one}/history`, async ({ params }) => {
      await latency();
      return find(rows(kind), params.id as string) ? json(historyOf(params.id as string)) : missing();
    }),
  ];
});
