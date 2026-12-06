// Карта горячих клавиш приложения — то, что показывает окно «Горячие клавиши» (?).
// Клавиша записывается как на клавиатуре: «Ctrl+A» — сочетание, несколько строк в keys — варианты.
// При новой клавише в коде её нужно дописать сюда.

export type HotkeyRow = { keys: string[]; text: string };
export type HotkeySection = { id: string; title: string; rows: HotkeyRow[]; note?: string };

/** Разделы экранов; id совпадает с результатом screenOf */
const screens: HotkeySection[] = [
  {
    id: 'disciplines',
    title: 'Дисциплины',
    rows: [
      { keys: ['Enter'], text: 'В списке дисциплин: перейти к её записям' },
      { keys: ['Esc'], text: 'В записях без открытой записи и без выбора: вернуться к списку дисциплин' },
    ],
    note: 'Распределение без мыши: ↓ к записи, Enter, имя преподавателя, Enter — фокус снова в таблице, ↓ к следующей.',
  },
  {
    id: 'teacher',
    title: 'Преподаватель',
    rows: [
      { keys: ['←', '→'], text: 'Предыдущий или следующий преподаватель ведомости' },
      { keys: ['Esc'], text: 'В записях без открытой записи: вернуться к ведомости' },
    ],
  },
  {
    id: 'log',
    title: 'Журнал',
    rows: [
      { keys: ['Enter'], text: 'В ленте: перейти к изменениям операции' },
      { keys: ['Esc'], text: 'В изменениях: вернуться к ленте' },
    ],
  },
];

const common: HotkeySection[] = [
  {
    id: 'common',
    title: 'Везде',
    rows: [
      { keys: ['/'], text: 'Поиск на экране' },
      { keys: ['?'], text: 'Горячие клавиши' },
      { keys: ['Esc'], text: 'В поиске: очистить; в пустом поиске — вернуться в таблицу' },
    ],
  },
  {
    id: 'table',
    title: 'Таблица',
    rows: [
      { keys: ['↑', '↓'], text: 'Предыдущая или следующая строка' },
      { keys: ['PgUp', 'PgDn'], text: 'На страницу выше или ниже' },
      { keys: ['Home', 'End'], text: 'Первая или последняя строка' },
      { keys: ['Enter'], text: 'Открыть строку: фокус в панель или карточку' },
      { keys: ['Space'], text: 'Выбрать строку или снять выбор (где у строк есть галочки)' },
      { keys: ['Ctrl+A'], text: 'Выбрать все строки' },
      { keys: ['Esc'], text: 'Снять выбор; если выбора нет — закрыть строку' },
    ],
  },
  {
    id: 'panel',
    title: 'Панель записи и карточка',
    rows: [
      { keys: ['Tab', 'Shift+Tab'], text: 'Следующее или предыдущее поле' },
      { keys: ['Enter'], text: 'В поле: сохранить' },
      { keys: ['Esc'], text: 'В поле с правкой: вернуть сохранённое значение; иначе — вернуться в таблицу' },
    ],
  },
  {
    id: 'dialog',
    title: 'Диалоги и история',
    rows: [
      { keys: ['Enter'], text: 'Подтвердить' },
      { keys: ['Esc'], text: 'Отменить или закрыть' },
    ],
  },
];

/** Экран по адресу — для раздела «этот экран» */
export function screenOf(pathname: string): string | undefined {
  if (/^\/years\/[^/]+\/disciplines(\/|$)/.test(pathname)) return 'disciplines';
  if (/^\/years\/[^/]+\/teachers\/[^/]+/.test(pathname)) return 'teacher';
  if (/^\/years\/[^/]+\/log$/.test(pathname) || pathname === '/catalog-log') return 'log';
  return undefined;
}

/** Разделы в порядке показа: сначала текущий экран, затем общие, затем остальные экраны */
export function hotkeySections(pathname: string): { current?: HotkeySection; common: HotkeySection[]; other: HotkeySection[] } {
  const id = screenOf(pathname);
  return {
    current: screens.find((s) => s.id === id),
    common,
    other: screens.filter((s) => s.id !== id),
  };
}
