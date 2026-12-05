// Выпадающее меню (React Aria Menu): бургер, «Пометить ▾», «Отдать остаток ▾».
import type { ReactNode } from 'react';
import { Menu, MenuItem, MenuTrigger, Popover, Separator } from 'react-aria-components';
import { cx } from '@/lib/cx';
import { Button, type ButtonVariant } from './Button';
import { listItemClass } from './fields';

export type MenuAction = { id: string; label: ReactNode; textValue?: string; onAction: () => void; isDisabled?: boolean } | 'separator';

export function MenuButton({
  label,
  icon,
  items,
  variant = 'secondary',
  compact,
  ariaLabel,
  placement = 'bottom start',
  className,
  isDisabled,
}: {
  label?: ReactNode;
  icon?: ReactNode;
  items: MenuAction[];
  variant?: ButtonVariant;
  compact?: boolean;
  ariaLabel?: string;
  placement?: 'bottom start' | 'bottom end';
  className?: string;
  isDisabled?: boolean;
}) {
  const disabledKeys = items.flatMap((i) => (i !== 'separator' && i.isDisabled ? [i.id] : []));
  return (
    <MenuTrigger>
      <Button variant={variant} compact={compact} icon={icon} aria-label={ariaLabel} className={className} isDisabled={isDisabled}>
        {label}
      </Button>
      <Popover placement={placement} className="min-w-48 rounded-sm border border-border bg-bg">
        <Menu
          className="scroll-y max-h-96 py-1 outline-none"
          disabledKeys={disabledKeys}
          onAction={(k) => {
            const it = items.find((i) => i !== 'separator' && i.id === k);
            if (it && it !== 'separator') it.onAction();
          }}
        >
          {items.map((i, n) =>
            i === 'separator' ? (
              <Separator key={`sep${n}`} className="my-1 border-t border-border" />
            ) : (
              <MenuItem
                key={i.id}
                id={i.id}
                textValue={i.textValue ?? (typeof i.label === 'string' ? i.label : i.id)}
                className={cx(listItemClass, 'gap-2 data-[disabled]:text-muted')}
              >
                {i.label}
              </MenuItem>
            ),
          )}
        </Menu>
      </Popover>
    </MenuTrigger>
  );
}
