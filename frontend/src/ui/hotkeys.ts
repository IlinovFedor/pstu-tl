// Общие настройки глобальных горячих клавиш (react-hotkeys-hook).
// Клавиша сравнивается по физическому положению (event.code), поэтому `/` и `?` работают и в русской раскладке.
// В полях ввода библиотека хоткеи не вызывает сама; здесь добавлены диалоги, панель истории, списки и меню.
import type { Options } from 'react-hotkeys-hook';

const OVERLAY = '[role=dialog], [role=alertdialog], [role=listbox], [role=menu]';

/** Фокус внутри диалога, панели истории, выпадающего списка или меню: глобальные клавиши заняты ими */
export function inOverlay(e: KeyboardEvent) {
  return e.target instanceof Element && !!e.target.closest(OVERLAY);
}

export const globalHotkey: Options = { ignoreEventWhen: inOverlay, preventDefault: true };
