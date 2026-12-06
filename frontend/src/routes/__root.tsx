import { useEffect } from 'react';
import type { QueryClient } from '@tanstack/react-query';
import { createRootRouteWithContext, Outlet, useRouterState } from '@tanstack/react-router';
import { Header } from '@/shell/Header';
import { installFocusKeeper } from '@/ui/focus';
import { Panel } from '@/ui/Panel';

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: Root,
  notFoundComponent: () => (
    <Panel title="Страница не найдена" className="h-full">
      <div className="px-3 py-2 text-muted">Такого адреса нет. Выберите раздел в шапке.</div>
    </Panel>
  ),
});

function Root() {
  useEffect(installFocusKeeper, []);
  const isLogin = useRouterState({ select: (s) => s.location.pathname === '/login' });
  if (isLogin) return <Outlet />;
  return (
    <div className="flex h-dvh flex-col">
      <Header />
      <main className="min-h-0 flex-1">
        <Outlet />
      </main>
    </div>
  );
}
