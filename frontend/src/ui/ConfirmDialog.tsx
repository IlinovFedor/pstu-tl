// Подтверждение массовых операций и удалений.
// Текст говорит, что произойдёт и в каком объёме; кнопка называет глагол; Enter подтверждает, Esc отменяет.
//   const confirm = useConfirm();
//   if (await confirm({ title: 'Удалить запись?', text: '…', action: 'Удалить' })) …
import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from 'react';
import { Button } from './Button';
import { DialogBody, DialogFooter, ModalDialog } from './Dialog';
import { returnFocusToGrid } from './focus';

export type ConfirmOptions = {
  title: string;
  /** Что именно произойдёт и в каком объёме */
  text: ReactNode;
  /** Глагол на кнопке: «Назначить», «Удалить», «Откатить» */
  action: string;
};

type Pending = ConfirmOptions & { resolve: (ok: boolean) => void };

const Ctx = createContext<((o: ConfirmOptions) => Promise<boolean>) | null>(null);

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [pending, setPending] = useState<Pending | null>(null);
  const ref = useRef<Pending | null>(null);

  const confirm = useCallback(
    (o: ConfirmOptions) =>
      new Promise<boolean>((resolve) => {
        ref.current?.resolve(false);
        const p = { ...o, resolve };
        ref.current = p;
        setPending(p);
      }),
    [],
  );

  const close = (ok: boolean) => {
    ref.current?.resolve(ok);
    ref.current = null;
    setPending(null);
    // диалог возвращает фокус туда, откуда открыт; если того элемента уже нет (пункт меню) — в таблицу
    returnFocusToGrid();
  };

  return (
    <Ctx.Provider value={confirm}>
      {children}
      <ConfirmDialog
        isOpen={!!pending}
        title={pending?.title ?? ''}
        text={pending?.text}
        action={pending?.action ?? ''}
        onConfirm={() => close(true)}
        onCancel={() => close(false)}
      />
    </Ctx.Provider>
  );
}

export function useConfirm() {
  const c = useContext(Ctx);
  if (!c) throw new Error('useConfirm вне ConfirmProvider');
  return c;
}

export function ConfirmDialog({
  isOpen,
  title,
  text,
  action,
  onConfirm,
  onCancel,
}: {
  isOpen: boolean;
  title: string;
  text: ReactNode;
  action: string;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  return (
    <ModalDialog isOpen={isOpen} onOpenChange={(o) => !o && onCancel()} title={title} role="alertdialog" width={440}>
      <DialogBody>
        <div className="text-base">{text}</div>
      </DialogBody>
      <DialogFooter>
        <Button onPress={onCancel}>Отмена</Button>
        <Button variant="primary" autoFocus onPress={onConfirm}>
          {action}
        </Button>
      </DialogFooter>
    </ModalDialog>
  );
}
