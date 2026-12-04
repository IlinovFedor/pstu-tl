import { createFileRoute, redirect } from '@tanstack/react-router';
import { CatalogPage } from '@/features/catalog/CatalogPage';
import { isKind } from '@/features/catalog/spec';

export type CatalogSearch = {
  q?: string;
  /** показывать удалённые */
  deleted?: boolean;
  /** открыта форма создания */
  new?: boolean;
  /** открыта история выбранного объекта */
  history?: boolean;
};

const flag = (v: unknown) => (v === true || v === 'true' ? true : undefined);

export const Route = createFileRoute('/catalog/$kind/{-$id}')({
  validateSearch: (s: Record<string, unknown>): CatalogSearch => ({
    // ?q=201 роутер читает числом
    q: typeof s.q === 'string' || typeof s.q === 'number' ? String(s.q) || undefined : undefined,
    deleted: flag(s.deleted),
    new: flag(s.new),
    history: flag(s.history),
  }),
  beforeLoad: ({ params }) => {
    if (!isKind(params.kind)) throw redirect({ to: '/catalog/$kind/{-$id}', params: { kind: 'faculties' } });
  },
  component: Catalog,
});

function Catalog() {
  const { kind } = Route.useParams();
  return isKind(kind) ? <CatalogPage key={kind} kind={kind} /> : null;
}
