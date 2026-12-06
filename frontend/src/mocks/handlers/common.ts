// GET-списки справочников, пользователей и годов. Нужны всем экранам (комбобоксы, шапка).
// Мутации справочников, пользователей и годов — в handlers/<область>.ts своих экранов.
import { http } from 'msw';
import { clone, db, find, groupResponse, isService, userResponse } from '../db';
import { API, boolParam, json, latency, notFound } from '../http';

const withDeleted = <T extends { deletedAt: string | null }>(list: T[], url: URL) =>
  boolParam(url, 'showDeleted') ? list : list.filter((x) => !x.deletedAt);

const simple = ['faculties', 'departments', 'buildings', 'specializations', 'disciplines'] as const;

export const handlers = [
  ...simple.map((kind) =>
    http.get(`${API}/${kind}`, async ({ request }) => {
      await latency();
      return json(clone(withDeleted(db[kind], new URL(request.url))));
    }),
  ),
  http.get(`${API}/classrooms`, async ({ request }) => {
    await latency();
    return json(
        withDeleted(db.classrooms, new URL(request.url)).map(({ buildingId, ...c }) => ({
          ...c,
          building: { id: buildingId, name: find(db.buildings, buildingId)?.name ?? '?' },
        })),
    );
  }),
  http.get(`${API}/groups`, async ({ request }) => {
    await latency();
    return json(withDeleted(db.groups, new URL(request.url)).map(groupResponse));
  }),
  http.get(`${API}/users`, async ({ request }) => {
    await latency();
    const url = new URL(request.url);
    const hasPassword = boolParam(url, 'hasPassword');
    // служебных пользователей в списке нет (описание GetUsers)
    const list = withDeleted(db.users, url)
      .filter((u) => !isService(u))
      .filter((u) => hasPassword === undefined || u.hasPassword === hasPassword);
    return json(list.map(userResponse));
  }),
  http.get(`${API}/years`, async ({ request }) => {
    await latency();
    return json(clone(withDeleted(db.years, new URL(request.url))));
  }),
  http.get(`${API}/years/:yearId`, async ({ params }) => {
    await latency();
    const y = find(db.years, params.yearId as string);
    return (y ? json(clone(y)) : notFound('unknownYear'));
  }),
];
