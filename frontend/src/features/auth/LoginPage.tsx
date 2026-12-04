// Вход: форма 320px посередине экрана. После входа — на `next` или на последний год.
// Нет ни регистрации, ни «Забыли пароль», ни смены пароля при входе (screens.md, «Фундамент: вход»).
import { useState, type FormEvent } from 'react';
import { getRouteApi, useNavigate, useRouter } from '@tanstack/react-router';
import { useLogin } from '@/api/queries/common';
import { Button } from '@/ui/Button';
import { FormError } from '@/ui/DataState';
import { Field, TextInput } from '@/ui/fields';

const route = getRouteApi('/login');

export function LoginPage() {
  const { next } = route.useSearch();
  const navigate = useNavigate();
  const router = useRouter();
  const login = useLogin();
  const [form, setForm] = useState({ login: '', password: '' });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!form.login.trim() || !form.password) return;
    login.mutate(
      { login: form.login.trim(), password: form.password },
      {
        onSuccess: () => {
          if (next) router.history.push(next);
          else void navigate({ to: '/' });
        },
      },
    );
  };

  return (
    <div className="flex h-dvh items-center justify-center bg-bg">
      <form onSubmit={submit} className="flex w-[320px] flex-col gap-3 border-t border-rule pt-2" aria-label="Вход">
        <h1 className="text-md font-bold">Нагрузка кафедры</h1>
        <Field label="Логин" htmlFor="login">
          <TextInput
            id="login"
            autoFocus
            autoComplete="username"
            value={form.login}
            onChange={(v) => setForm((f) => ({ ...f, login: v }))}
          />
        </Field>
        <Field label="Пароль" htmlFor="password">
          <TextInput
            id="password"
            type="password"
            autoComplete="current-password"
            value={form.password}
            onChange={(v) => setForm((f) => ({ ...f, password: v }))}
          />
        </Field>
        <Button type="submit" variant="primary" isDisabled={login.isPending || !form.login.trim() || !form.password}>
          {login.isPending ? 'Вход…' : 'Войти'}
        </Button>
        <FormError error={login.error} />
      </form>
    </div>
  );
}
