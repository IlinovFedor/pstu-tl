import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { ConfirmProvider } from './ui/ConfirmDialog';
import { ToastProvider } from './ui/Toast';
import { queryClient, router } from './router';
import './index.css';

async function start() {
  // TODO: убрать, когда появится вход (POST /auth/login ставит куку сам). Сервер требует куку session
  // по спеке, но пока не проверяет её значение
  document.cookie = 'session=dev; path=/; SameSite=Lax';
  // pnpm dev:mock — MSW в браузере. Код экранов от режима не зависит
  if (import.meta.env.VITE_MOCK === '1') {
    const { worker } = await import('./mocks/browser');
    await worker.start({ quiet: true });
  }
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <ConfirmProvider>
            <RouterProvider router={router} />
          </ConfirmProvider>
        </ToastProvider>
      </QueryClientProvider>
    </StrictMode>,
  );
}

void start();
