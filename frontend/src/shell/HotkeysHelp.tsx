// Окно «Горячие клавиши»: открывается по ? и из бургера. Раздел текущего экрана идёт первым.
import { Fragment } from 'react';
import { useRouterState } from '@tanstack/react-router';
import { Button } from '@/ui/Button';
import { DialogBody, DialogFooter, ModalDialog } from '@/ui/Dialog';
import { hotkeySections, type HotkeySection } from './hotkeyMap';

function Combo({ combo }: { combo: string }) {
  const parts = combo === '+' ? ['+'] : combo.split('+');
  return (
    <span className="inline-flex items-center gap-0.5 whitespace-nowrap">
      {parts.map((p, i) => (
        <Fragment key={i}>
          {i > 0 && <span className="text-muted">+</span>}
          <kbd className="inline-block min-w-6 rounded-sm border border-border bg-surface px-1 text-center font-sans text-sm">{p}</kbd>
        </Fragment>
      ))}
    </span>
  );
}

function Section({ section, title }: { section: HotkeySection; title?: string }) {
  return (
    <section className="break-inside-avoid pb-3">
      <h3 className="border-b border-border pb-1 text-sm font-medium text-muted">{title ?? section.title}</h3>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 pt-1">
        {section.rows.map((r, i) => (
          <Fragment key={i}>
            <dt className="flex items-start gap-1 pt-px">
              {r.keys.map((k) => (
                <Combo key={k} combo={k} />
              ))}
            </dt>
            <dd>{r.text}</dd>
          </Fragment>
        ))}
      </dl>
      {section.note && <p className="pt-1 text-sm text-muted">{section.note}</p>}
    </section>
  );
}

export function HotkeysHelp({ isOpen, onClose }: { isOpen: boolean; onClose: () => void }) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { current, common, other } = hotkeySections(pathname);
  return (
    <ModalDialog isOpen={isOpen} onOpenChange={(o) => !o && onClose()} title="Горячие клавиши" width={800}>
      <DialogBody className="columns-2 gap-6">
        {current && <Section section={current} title={`Этот экран · ${current.title}`} />}
        {common.map((s) => (
          <Section key={s.id} section={s} />
        ))}
        {other.map((s) => (
          <Section key={s.id} section={s} />
        ))}
      </DialogBody>
      <DialogFooter>
        <Button variant="primary" autoFocus onPress={onClose}>
          Закрыть
        </Button>
      </DialogFooter>
    </ModalDialog>
  );
}
