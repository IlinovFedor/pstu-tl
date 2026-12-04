// Диалоги паролей: одноразовый показ выданных временных паролей и смена пароля одного пользователя.
import { useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import { Copy, Printer } from 'lucide-react';
import { useChangePassword, type IssuedPassword } from '@/api/queries/users';
import type { UserResponse } from '@/api/types';
import { Button } from '@/ui/Button';
import { FormError } from '@/ui/DataState';
import { DialogBody, DialogFooter, ModalDialog } from '@/ui/Dialog';
import { Field, TextInput } from '@/ui/fields';
import { Icon } from '@/ui/Icon';
import { useToast } from '@/ui/Toast';

function PasswordTable({ list }: { list: IssuedPassword[] }) {
  return (
    <table className="w-full text-left">
      <thead>
        <tr className="text-sm text-muted">
          <th className="h-8 border-b border-border pr-3 font-medium">ФИО</th>
          <th className="h-8 border-b border-border pr-3 font-medium">Логин</th>
          <th className="h-8 border-b border-border font-medium">Временный пароль</th>
        </tr>
      </thead>
      <tbody>
        {list.map((u) => (
          <tr key={u.id}>
            <td className="h-8 border-b border-border pr-3">{u.name}</td>
            <td className="h-8 border-b border-border pr-3">{u.login}</td>
            <td className="h-8 border-b border-border font-medium select-all">{u.password}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function IssuedDialog({ list, onClose }: { list: IssuedPassword[] | null; onClose: () => void }) {
  const toast = useToast();
  const copy = async () => {
    const text = (list ?? []).map((u) => `${u.name}\t${u.login}\t${u.password}`).join('\n');
    try {
      await navigator.clipboard.writeText(text);
      toast.info('Скопировано');
    } catch (e) {
      toast.error(e, 'Не скопировано');
    }
  };
  return (
    <>
      {/* случайный клик мимо или Esc не должны уничтожить пароли, поэтому закрывает только кнопка */}
      <ModalDialog isOpen={!!list} onOpenChange={() => {}} isDismissable={false} title="Временные пароли" width={560}>
        <DialogBody>
          <p className="mb-2">Пароли показываются один раз. Скопируйте или распечатайте их до закрытия.</p>
          {list && <PasswordTable list={list} />}
        </DialogBody>
        <DialogFooter>
          <Button icon={<Icon as={Printer} />} onPress={() => window.print()}>
            Печать
          </Button>
          <Button icon={<Icon as={Copy} />} onPress={() => void copy()}>
            Скопировать всё
          </Button>
          <Button variant="primary" autoFocus onPress={onClose}>
            Закрыть
          </Button>
        </DialogFooter>
      </ModalDialog>
      {/* на печать уходит только этот лист: остальная страница и диалог скрыты */}
      {list &&
        createPortal(
          <div data-print-sheet className="hidden print:block">
            <style>{'@media print { body > :not([data-print-sheet]) { display: none !important; } }'}</style>
            <PasswordTable list={list} />
          </div>,
          document.body,
        )}
    </>
  );
}

export function ChangePasswordDialog({ user, onClose }: { user: UserResponse; onClose: () => void }) {
  const change = useChangePassword(user.id);
  const toast = useToast();
  const [password, setPassword] = useState('');
  const [touched, setTouched] = useState(false);
  const error = touched && !password ? 'Введите новый пароль' : undefined;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (!password || change.isPending) return;
    change.mutate(password, {
      onSuccess: () => {
        toast.info(`Пароль изменён: ${user.name}`);
        onClose();
      },
    });
  };

  return (
    <ModalDialog isOpen onOpenChange={(o) => !o && onClose()} title={`Сменить пароль · ${user.name}`} width={400}>
      <form onSubmit={submit} className="flex min-h-0 flex-col">
        <DialogBody className="flex flex-col gap-3">
          <FormError error={change.error} />
          <Field label="Новый пароль" error={error} hint="Прежний пароль перестанет действовать.">
            <TextInput
              autoFocus
              type="password"
              autoComplete="new-password"
              aria-label="Новый пароль"
              value={password}
              invalid={!!error}
              onChange={setPassword}
            />
          </Field>
        </DialogBody>
        <DialogFooter>
          <Button onPress={onClose}>Отмена</Button>
          <Button type="submit" variant="primary" isDisabled={change.isPending}>
            Сменить
          </Button>
        </DialogFooter>
      </form>
    </ModalDialog>
  );
}
