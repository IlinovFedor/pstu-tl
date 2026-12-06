// Шапка 40px: название, переключатель года, вкладки года, бургер, меню пользователя.
import { useState } from 'react';
import { Link, useNavigate, useRouterState } from '@tanstack/react-router';
import { LogOut, Menu as MenuIcon, Moon, Sun, User } from 'lucide-react';
import { useHotkeys } from 'react-hotkeys-hook';
import { useLogout, useMe, useYears } from '@/api/queries/common';
import { formatYearName } from '@/lib/format';
import { cx } from '@/lib/cx';
import { Icon } from '@/ui/Icon';
import { MenuButton } from '@/ui/Menu';
import { Select } from '@/ui/fields';
import { globalHotkey } from '@/ui/hotkeys';
import { HotkeysHelp } from './HotkeysHelp';
import { setTheme, useTheme } from './theme';
import { lastYear, useCurrentYearId } from './year';

const tabs = [
  { to: '/years/$yearId/disciplines/{-$disciplineId}', label: 'Дисциплины', match: 'disciplines' },
  { to: '/years/$yearId/teachers', label: 'Преподаватели', match: 'teachers' },
  { to: '/years/$yearId/staff', label: 'Состав', match: 'staff' },
  { to: '/years/$yearId/import', label: 'Импорт', match: 'import' },
  { to: '/years/$yearId/export', label: 'Экспорт', match: 'export' },
  { to: '/years/$yearId/reports', label: 'Отчёты', match: 'reports' },
  { to: '/years/$yearId/log', label: 'Журнал', match: 'log' },
] as const;

export function Header() {
  const yearId = useCurrentYearId();
  const years = useYears();
  const me = useMe();
  const logout = useLogout();
  const theme = useTheme();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const section = pathname.match(/^\/years\/[^/]+\/([^/]+)/)?.[1];
  const [help, setHelp] = useState(false);
  useHotkeys('shift+slash', () => setHelp(true), globalHotkey);

  const switchYear = (id: string) => {
    lastYear.set(id);
    // остаёмся на той же вкладке, выбранная сущность другого года не нужна
    const tab = tabs.find((t) => t.match === section) ?? tabs[0];
    void navigate({ to: tab.to, params: { yearId: id } });
  };

  return (
    <header data-app-header className="flex h-10 shrink-0 items-stretch gap-4 border-b border-border bg-bg px-3">
      <Link to="/" className="flex items-center text-md font-bold whitespace-nowrap hover:text-hover">
        Нагрузка кафедры
      </Link>
      <div className="flex items-center">
        <Select
          label="Учебный год"
          className="w-28"
          value={yearId ?? null}
          onChange={switchYear}
          placeholder="Год"
          options={(years.data ?? [])
            .filter((y) => !y.deletedAt)
            .sort((a, b) => b.name - a.name)
            .map((y) => ({ id: y.id, label: formatYearName(y.name) }))}
        />
      </div>
      <nav aria-label="Разделы года" className="flex items-stretch">
        {tabs.map((t) => {
          const active = section === t.match;
          return (
            <Link
              key={t.match}
              to={t.to}
              params={{ yearId: yearId ?? '' }}
              disabled={!yearId}
              aria-current={active ? 'page' : undefined}
              className={cx(
                'flex items-center border-b-2 px-3 whitespace-nowrap hover:bg-hover hover:text-on-hover',
                active ? 'border-accent font-medium text-text' : 'border-transparent text-muted',
              )}
            >
              {t.label}
            </Link>
          );
        })}
      </nav>
      <div className="ml-auto flex items-center gap-1">
        <MenuButton
          variant="quiet"
          ariaLabel="Меню"
          placement="bottom end"
          icon={<Icon as={MenuIcon} />}
          items={[
            { id: 'diff', label: 'Сравнение с другим годом', isDisabled: !yearId, onAction: () => void navigate({ to: '/years/$yearId/diff', params: { yearId: yearId! } }) },
            { id: 'settings', label: 'Год: параметры и автоматизации', isDisabled: !yearId, onAction: () => void navigate({ to: '/years/$yearId/settings', params: { yearId: yearId! } }) },
            'separator',
            { id: 'years', label: 'Годы', onAction: () => void navigate({ to: '/years' }) },
            { id: 'catalog', label: 'Справочники', onAction: () => void navigate({ to: '/catalog' }) },
            { id: 'users', label: 'Пользователи', onAction: () => void navigate({ to: '/users' }) },
            { id: 'catalog-log', label: 'Журнал справочников', onAction: () => void navigate({ to: '/catalog-log' }) },
            'separator',
            {
              id: 'hotkeys',
              label: (
                <>
                  Горячие клавиши<span className="ml-auto pl-4 text-muted">?</span>
                </>
              ),
              textValue: 'Горячие клавиши',
              onAction: () => setHelp(true),
            },
          ]}
        />
        <MenuButton
          variant="quiet"
          placement="bottom end"
          icon={<Icon as={User} />}
          label={<span className="max-w-48 truncate">{me.data?.name ?? '…'}</span>}
          items={[
            {
              id: 'theme',
              label: (
                <>
                  <Icon as={theme === 'dark' ? Sun : Moon} />
                  {theme === 'dark' ? 'Светлая тема' : 'Тёмная тема'}
                </>
              ),
              textValue: 'Тема',
              onAction: () => setTheme(theme === 'dark' ? 'light' : 'dark'),
            },
            {
              id: 'logout',
              label: (
                <>
                  <Icon as={LogOut} />
                  Выйти
                </>
              ),
              textValue: 'Выйти',
              onAction: () => logout.mutate(undefined, { onSettled: () => void navigate({ to: '/login' }) }),
            },
          ]}
        />
      </div>
      <HotkeysHelp isOpen={help} onClose={() => setHelp(false)} />
    </header>
  );
}
