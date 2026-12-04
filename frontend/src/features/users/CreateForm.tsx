import { useState, type FormEvent } from 'react';
import { useCreateUser } from '@/api/queries/users';
import { isApiError } from '@/api/errors';
import { Button } from '@/ui/Button';
import { FormError } from '@/ui/DataState';
import { Field, TextInput } from '@/ui/fields';
import { draftErrors, normalizeLogin, toRequest, type Draft } from './form';
import { RoleFields } from './UserFields';

export function CreateForm({ onCancel, onCreated }: { onCancel: () => void; onCreated: (id: string) => void }) {
  const create = useCreateUser();
  const [draft, setDraft] = useState<Draft>({ name: '', login: '', role: null, departmentId: null, wage: null });
  const [password, setPassword] = useState('');
  const [touched, setTouched] = useState(false);
  const errors = touched ? draftErrors(draft, false) : {};
  const duplicate = isApiError(create.error, 'codeDuplicateLogin');

  const patch = (p: Partial<Draft>) => {
    create.reset();
    setDraft((d) => ({ ...d, ...p }));
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (Object.keys(draftErrors(draft, false)).length || create.isPending) return;
    // пустой логин подставляет сервер, поэтому проверяем тело с заглушкой и убираем её
    const body = toRequest({ ...draft, login: draft.login || 'auto' });
    if (!body) return;
    const login = normalizeLogin(draft.login);
    create.mutate(
      { ...body, login: login || undefined, password: password || undefined },
      { onSuccess: (u) => onCreated(u.id) },
    );
  };

  return (
    <form
      onSubmit={submit}
      // Esc в открытом списке закрывает список, а не форму
      onKeyDown={(e) => e.key === 'Escape' && !e.defaultPrevented && (e.target as HTMLElement).ariaExpanded !== 'true' && onCancel()}
      className="flex flex-col gap-3"
    >
      {!duplicate && <FormError error={create.error} />}
      <Field label="ФИО" error={errors.name}>
        <TextInput autoFocus aria-label="ФИО" value={draft.name} invalid={!!errors.name} onChange={(name) => patch({ name })} />
      </Field>
      <Field
        label="Логин"
        hint="Если оставить пустым, сервер составит из ФИО."
        error={duplicate ? <FormError error={create.error} /> : errors.login}
      >
        <TextInput
          aria-label="Логин"
          autoComplete="off"
          value={draft.login}
          invalid={duplicate || !!errors.login}
          onChange={(login) => patch({ login })}
        />
      </Field>
      <RoleFields values={draft} errors={errors} currentRole={null} onChange={patch} />
      <Field label="Начальный пароль" hint="Необязательно. Без пароля пользователь не сможет войти.">
        <TextInput
          type="password"
          aria-label="Начальный пароль"
          autoComplete="new-password"
          value={password}
          onChange={setPassword}
        />
      </Field>
      <div className="flex gap-2">
        <Button type="submit" variant="primary" isDisabled={create.isPending}>
          Создать
        </Button>
        <Button onPress={onCancel}>Отмена</Button>
      </div>
    </form>
  );
}
