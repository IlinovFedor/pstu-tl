// Фокус не теряется. Когда он падает на body (открыт новый экран, закрылся диалог или панель истории,
// исчезла кнопка, на которой он стоял), клавиши навигации уходят в «домашнюю» таблицу экрана:
// последнюю таблицу, где был фокус, а если её больше нет — первую таблицу экрана.
// Со ссылки вкладки в шапке ↑ ↓ тоже уходят в таблицу: после клика по вкладке фокус остаётся на ссылке.

const GRID = '[role=grid]';
/** Клавиши, которые переносятся в таблицу, когда фокус потерян */
const FROM_BODY = new Set(['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', 'Enter', ' ', 'Escape']);
/** Клавиши, которые переносятся в таблицу со ссылки шапки (Enter и Space нужны самой ссылке) */
const FROM_HEADER_LINK = new Set(['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown']);

let lastGrid: HTMLElement | null = null;
let lastLabel: string | null = null;

function homeGrid(): HTMLElement | null {
  if (lastGrid?.isConnected) return lastGrid;
  // таблица пересоздана (другая дисциплина, новые данные): ищем такую же по подписи
  const same = lastLabel ? document.querySelector<HTMLElement>(`main ${GRID}[aria-label="${CSS.escape(lastLabel)}"]`) : null;
  return same ?? document.querySelector<HTMLElement>(`main ${GRID}`);
}

const isLost = () => !document.activeElement || document.activeElement === document.body;

function lostFor(e: KeyboardEvent) {
  if (isLost()) return FROM_BODY.has(e.key);
  const a = document.activeElement;
  return !e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && !!a?.matches('[data-app-header] a') && FROM_HEADER_LINK.has(e.key);
}

/** Вернуть фокус в таблицу, если он потерян. Вызывается после закрытия панелей и диалогов */
export function returnFocusToGrid() {
  const check = () => {
    if (isLost()) homeGrid()?.focus({ preventScroll: true });
  };
  requestAnimationFrame(check);
  // React Aria возвращает фокус на кнопку-источник позже, уже после размонтирования диалога
  setTimeout(check, 100);
}

/** Поставить фокус в таблицу экрана сразу. Ложь — таблицы нет */
export function focusGrid(): boolean {
  const g = homeGrid();
  g?.focus({ preventScroll: true });
  return !!g;
}

/** Подключается один раз в корне приложения */
export function installFocusKeeper() {
  const onFocusIn = (e: FocusEvent) => {
    const g = e.target instanceof Element ? e.target.closest<HTMLElement>(GRID) : null;
    if (g?.closest('main')) {
      lastGrid = g;
      lastLabel = g.getAttribute('aria-label');
    }
  };
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.defaultPrevented || !lostFor(e)) return;
    const g = homeGrid();
    if (!g) return;
    e.preventDefault();
    g.focus({ preventScroll: true });
    // то же нажатие отдаётся таблице, чтобы первая клавиша не пропадала
    g.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: e.key,
        code: e.code,
        ctrlKey: e.ctrlKey,
        shiftKey: e.shiftKey,
        altKey: e.altKey,
        metaKey: e.metaKey,
        bubbles: true,
        cancelable: true,
      }),
    );
  };
  document.addEventListener('focusin', onFocusIn);
  window.addEventListener('keydown', onKeyDown);
  return () => {
    document.removeEventListener('focusin', onFocusIn);
    window.removeEventListener('keydown', onKeyDown);
  };
}
