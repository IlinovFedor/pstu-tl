// Модальный диалог. Допустим только для подтверждения, формы создания и одноразового показа результата
// (ui-rules.md, «Без модалок для работы»). Рамка border, затемнение overlay, радиус 4px, без теней.
import type { ReactNode } from 'react';
import { Dialog as RacDialog, Heading, Modal, ModalOverlay } from 'react-aria-components';
import { cx } from '@/lib/cx';

export function ModalDialog({
  isOpen,
  onOpenChange,
  title,
  children,
  width = 480,
  role,
  isDismissable = true,
}: {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  title: ReactNode;
  children: ReactNode;
  width?: number;
  role?: 'dialog' | 'alertdialog';
  isDismissable?: boolean;
}) {
  return (
    <ModalOverlay
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={isDismissable}
      isKeyboardDismissDisabled={false}
      className="fixed inset-0 z-50 flex items-start justify-center bg-overlay pt-[12vh]"
    >
      <Modal className="max-h-[80vh] max-w-[calc(100vw-32px)] outline-none" style={{ width }}>
        <RacDialog role={role} className="flex max-h-[80vh] flex-col rounded-sm border border-border bg-bg outline-none">
          <div className="border-t-2 border-accent" />
          <Heading slot="title" className="px-4 pt-3 pb-2 text-md font-bold">
            {title}
          </Heading>
          {children}
        </RacDialog>
      </Modal>
    </ModalOverlay>
  );
}

/** Тело и подвал диалога */
export function DialogBody({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cx('scroll-y min-h-0 flex-1 px-4 pb-3', className)}>{children}</div>;
}

export function DialogFooter({ children }: { children: ReactNode }) {
  return <div className="flex shrink-0 items-center justify-end gap-2 border-t border-border px-4 py-3">{children}</div>;
}
