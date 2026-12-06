// pnpm keys — сценарии клавиатуры на моках: куда уходит фокус и что меняется в адресе после каждого нажатия.
// Браузер системный (/usr/bin/chromium). KEYS_URL=http://localhost:5173 — взять уже запущенный dev:mock.
// Русская раскладка проверяется событием с символом русской раскладки и физической клавишей (key «ф», code KeyA).
import { spawn, type ChildProcess } from 'node:child_process';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium, type Page } from 'playwright-core';
import { SEED } from '../src/mocks/ids.ts';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const PORT = 5198;

type Ctx = { page: Page; base: string };
type Check = { name: string; run: (c: Ctx) => Promise<void> };

async function settle(page: Page) {
  await page.waitForLoadState('networkidle').catch(() => {});
  await page.waitForTimeout(200);
}

const focused = (page: Page) =>
  page.evaluate(() => {
    const a = document.activeElement;
    if (!a || a === document.body) return 'body';
    return `${a.getAttribute('role') ?? a.tagName.toLowerCase()}:${a.getAttribute('aria-label') ?? ''}`;
  });

async function expectFocus(page: Page, want: string, step: string) {
  const got = await focused(page);
  if (got !== want) throw new Error(`${step}: фокус «${got}», ожидался «${want}»`);
}

function param(page: Page, name: string) {
  return new URL(page.url()).searchParams.get(name);
}

async function press(page: Page, key: string) {
  await page.keyboard.press(key);
  await settle(page);
}

/** Нажатие в русской раскладке: key — символ, code — физическая клавиша */
async function pressRu(page: Page, key: string, code: string, mods: { ctrlKey?: boolean; shiftKey?: boolean } = {}) {
  await page.evaluate(
    ([key, code, mods]) => {
      const t = document.activeElement ?? document.body;
      t.dispatchEvent(new KeyboardEvent('keydown', { key, code, bubbles: true, cancelable: true, ...mods }));
    },
    [key, code, mods] as const,
  );
  await settle(page);
}

const selectedRows = (page: Page, grid: string) =>
  page.locator(`[role=grid][aria-label="${grid}"] [role=row][aria-selected=true]`).count();

const disciplines = (c: Ctx) => `${c.base}/years/${SEED.year}/disciplines/${SEED.disciplineBig}`;

/** Записи по порядку, пока не найдётся без назначений: Enter ставит фокус в «Новый преподаватель» */
async function openUnassigned(page: Page) {
  for (let i = 0; i < 30; i++) {
    await press(page, 'ArrowDown');
    await press(page, 'Enter');
    if ((await focused(page)) === 'combobox:Новый преподаватель') return;
    await press(page, 'Escape');
  }
  throw new Error('в дисциплине нет записи без назначений');
}

const checks: Check[] = [
  {
    name: 'на новом экране ↓ сразу двигает строку',
    async run({ page, base }) {
      await page.goto(`${base}/years/${SEED.year}/disciplines`);
      await settle(page);
      await press(page, 'ArrowDown');
      await expectFocus(page, 'grid:Список дисциплин', '↓');
      if (!/\/disciplines\/[^/?]+/.test(page.url())) throw new Error('↓: дисциплина не выбрана');
    },
  },
  {
    name: '/ и Esc: поиск и обратно в таблицу, в том числе в русской раскладке',
    async run({ page, base }) {
      await page.goto(`${base}/years/${SEED.year}/disciplines`);
      await settle(page);
      await press(page, '/');
      await expectFocus(page, 'input:Поиск', '/');
      await press(page, 'Escape');
      await expectFocus(page, 'grid:Список дисциплин', 'Esc в пустом поиске');
      await pressRu(page, '.', 'Slash');
      await expectFocus(page, 'input:Поиск', '/ в русской раскладке');
    },
  },
  {
    name: '↓ Enter имя Enter ↓: назначение без мыши',
    async run(c) {
      const { page } = c;
      await page.goto(disciplines(c));
      await settle(page);
      await page.getByRole('grid', { name: 'Записи' }).focus();
      await openUnassigned(page);
      const record = param(page, 'record');
      await page.keyboard.type('Сидор');
      await settle(page);
      await press(page, 'ArrowDown');
      await page.keyboard.press('Enter');
      await expectFocus(page, 'grid:Записи', 'Enter в комбобоксе');
      await press(page, 'ArrowDown');
      if (param(page, 'record') === record) throw new Error('↓ после назначения пропала');
    },
  },
  {
    name: 'замена преподавателя возвращает фокус в таблицу',
    async run(c) {
      const { page } = c;
      await page.goto(`${disciplines(c)}?record=${SEED.recordOver}`);
      await settle(page);
      await page.getByRole('grid', { name: 'Записи' }).focus();
      await press(page, 'Enter');
      await expectFocus(page, 'combobox:Преподаватель', 'Enter в таблице');
      await page.keyboard.type('Сидор');
      await settle(page);
      await press(page, 'ArrowDown');
      await press(page, 'Enter');
      await expectFocus(page, 'grid:Записи', 'выбор преподавателя');
    },
  },
  {
    name: 'Ctrl+A в русской раскладке, Esc по уровням',
    async run(c) {
      const { page } = c;
      await page.goto(`${disciplines(c)}?record=${SEED.recordOver}`);
      await settle(page);
      await page.getByRole('grid', { name: 'Записи' }).focus();
      await pressRu(page, 'ф', 'KeyA', { ctrlKey: true });
      if ((await selectedRows(page, 'Записи')) < 2) throw new Error('Ctrl+A (ф) не выбрал записи');
      await press(page, 'Escape');
      if ((await selectedRows(page, 'Записи')) !== 0) throw new Error('Esc не снял выбор');
      await press(page, 'Escape');
      if (param(page, 'record')) throw new Error('второй Esc не закрыл запись');
      await press(page, 'Escape');
      await expectFocus(page, 'grid:Список дисциплин', 'третий Esc');
    },
  },
  {
    name: 'подтверждение из меню возвращает фокус в таблицу',
    async run(c) {
      const { page } = c;
      await page.goto(disciplines(c));
      await settle(page);
      await page.getByRole('grid', { name: 'Записи' }).focus();
      await press(page, 'ArrowDown');
      await press(page, 'Space');
      await page.getByRole('button', { name: /Пометить/ }).first().focus();
      await press(page, 'Enter');
      await press(page, 'Enter');
      await press(page, 'Enter');
      await expectFocus(page, 'grid:Записи', 'после подтверждения');
    },
  },
  {
    name: 'история: ← → не листают преподавателя, Esc возвращает в таблицу',
    async run({ page, base }) {
      await page.goto(`${base}/years/${SEED.year}/teachers/${SEED.teacherOverloaded}`);
      await settle(page);
      await press(page, 'ArrowDown');
      await page.getByRole('button', { name: 'История' }).first().click();
      await settle(page);
      await press(page, 'ArrowRight');
      if (!page.url().includes(SEED.teacherOverloaded)) throw new Error('→ в истории переключил преподавателя');
      await press(page, 'Escape');
      await expectFocus(page, 'grid:Записи', 'Esc в истории');
      await press(page, 'ArrowRight');
      if (page.url().includes(SEED.teacherOverloaded)) throw new Error('→ в таблице не переключил преподавателя');
    },
  },
  {
    name: 'из карточки преподавателя Esc в ведомость, ↓ работает',
    async run({ page, base }) {
      await page.goto(`${base}/years/${SEED.year}/teachers/${SEED.teacherOverloaded}`);
      await settle(page);
      await press(page, 'Escape');
      if (!/\/teachers(\?|$)/.test(page.url())) throw new Error('Esc не вернул в ведомость');
      const t = param(page, 't');
      await press(page, 'ArrowDown');
      if (param(page, 't') === t) throw new Error('↓ в ведомости не сработала');
    },
  },
  {
    name: 'справочник: Enter в карточку, Esc в таблицу',
    async run({ page, base }) {
      await page.goto(`${base}/catalog/groups`);
      await settle(page);
      await press(page, 'ArrowDown');
      await expectFocus(page, 'grid:Группы', '↓');
      await press(page, 'Enter');
      if ((await focused(page)).startsWith('grid')) throw new Error('Enter не перевёл фокус в карточку');
      await press(page, 'Escape');
      await expectFocus(page, 'grid:Группы', 'Esc в карточке');
    },
  },
  {
    name: 'годы: Enter в карточку',
    async run({ page, base }) {
      await page.goto(`${base}/years`);
      await settle(page);
      await press(page, 'ArrowDown');
      await expectFocus(page, 'grid:Учебные годы', '↓');
      await press(page, 'Enter');
      if ((await focused(page)).startsWith('grid')) throw new Error('Enter не перевёл фокус в карточку');
      await press(page, 'Escape');
      await expectFocus(page, 'grid:Учебные годы', 'Esc в карточке');
    },
  },
  {
    name: 'после клика по вкладке ↓ уходит в таблицу',
    async run({ page, base }) {
      await page.goto(`${base}/years/${SEED.year}/disciplines`);
      await settle(page);
      await page.getByRole('link', { name: 'Журнал' }).click();
      await settle(page);
      await press(page, 'ArrowDown');
      await expectFocus(page, 'grid:Операции', '↓ после вкладки');
    },
  },
  {
    name: '? открывает карту клавиш, в том числе в русской раскладке',
    async run({ page, base }) {
      await page.goto(`${base}/years/${SEED.year}/disciplines`);
      await settle(page);
      await press(page, 'Shift+Slash');
      if (!(await page.getByRole('dialog', { name: 'Горячие клавиши' }).isVisible())) throw new Error('? не открыл окно');
      await press(page, 'Escape');
      await pressRu(page, ',', 'Slash', { shiftKey: true });
      if (!(await page.getByRole('dialog', { name: 'Горячие клавиши' }).isVisible())) throw new Error('? в русской раскладке не открыл окно');
    },
  },
];

async function waitServer(url: string, ms = 30000) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    try {
      if ((await fetch(url)).ok) return;
    } catch {
      /* ещё не поднялся */
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error(`dev-сервер не ответил за ${ms} мс: ${url}`);
}

async function main() {
  let server: ChildProcess | undefined;
  let base = process.env.KEYS_URL;
  if (!base) {
    base = `http://localhost:${PORT}`;
    server = spawn(join(root, 'node_modules/.bin/vite'), ['--port', String(PORT), '--strictPort', '--bypass-lock'], {
      cwd: root,
      env: { ...process.env, VITE_MOCK: '1' },
      stdio: 'ignore',
    });
    await waitServer(base);
  }
  const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', headless: true });
  let failed = 0;
  try {
    for (const check of checks) {
      const ctx = await browser.newContext({ viewport: { width: 1366, height: 768 } });
      const page = await ctx.newPage();
      const errors: string[] = [];
      page.on('pageerror', (e) => errors.push(e.message));
      try {
        await check.run({ page, base });
        if (errors.length) throw new Error(`ошибка JS: ${errors[0]}`);
        console.log(`ok   ${check.name}`);
      } catch (e) {
        failed++;
        console.log(`FAIL ${check.name}\n     ${(e as Error).message.split('\n')[0]}`);
      }
      await ctx.close();
    }
  } finally {
    await browser.close();
    server?.kill();
  }
  if (failed) {
    console.log(`\nНе прошло: ${failed} из ${checks.length}`);
    process.exit(1);
  }
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
