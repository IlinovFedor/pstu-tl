// pnpm shots [маршрут…] — снимки экранов на 1366×768 в светлой и тёмной теме, режим моков.
// Браузер системный (/usr/bin/chromium), Playwright ничего не скачивает. Снимки — в frontend/.shots/.
//
// Маршрут: путь с подстановками из SEED (src/mocks/ids.ts) и шагами через «|»:
//   pnpm shots '/years/{year}/teachers'
//   pnpm shots '/years/{year}/disciplines/{disciplineBig}?record={recordOver}|name=disc-panel'
//   pnpm shots '/years/{year}/disciplines/{disciplineBig}?record={recordOver}|click=Править план|name=disc-plan'
// Шаги: click=<текст кнопки или ссылки>, key=<клавиша>, focus=<css-селектор>, wait=<мс>, name=<имя файла>.
// Без аргументов снимает все маршруты приложения. SHOTS_URL=http://localhost:5173 — взять уже запущенный dev:mock.
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium, type Page } from 'playwright-core';
import { SEED } from '../src/mocks/ids.ts';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const outDir = join(root, '.shots');
const PORT = 5199;

const DEFAULT_ROUTES = [
  '/login|name=login',
  '/years/{year}/disciplines|name=disciplines-empty',
  '/years/{year}/disciplines/{disciplineBig}|name=disciplines',
  '/years/{year}/disciplines/{disciplineBig}?record={recordOver}|name=disciplines-panel',
  '/years/{year}/disciplines/{disciplineBig}?record={recordOver}|click=Править план|name=disciplines-plan',
  '/years/{year}/teachers|name=teachers',
  '/years/{year}/teachers/{teacherOverloaded}|name=teacher',
  '/years/{year}/staff?id={teacherOverloaded}|name=staff',
  '/years/{year}/staff?new=true|name=staff-new',
  '/years/{year}/import|name=import',
  '/years/{year}/export|name=export',
  '/years/{year}/reports|name=reports',
  '/years/{year}/log|name=log',
  '/years/{year}/settings|name=settings',
  '/years/{year}/diff?target={yearPrev}|name=diff',
  '/years|name=years',
  '/catalog/groups|name=catalog',
  '/catalog-log|name=catalog-log',
  '/users|name=users',
];

const fill = (s: string) => s.replace(/\{(\w+)\}/g, (m, k: string) => (k in SEED ? SEED[k as keyof typeof SEED] : m));

type Spec = { path: string; steps: string[]; name: string };
function parse(arg: string): Spec {
  const [path, ...steps] = fill(arg).split('|');
  const named = steps.find((s) => s.startsWith('name='));
  const name = named ? named.slice(5) : path.replace(/[?#].*$/, '').replace(/^\//, '').replace(/[^\w-]+/g, '_') || 'root';
  return { path, steps: steps.filter((s) => !s.startsWith('name=')), name };
}

async function waitServer(url: string, ms = 30000) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    try {
      const r = await fetch(url);
      if (r.ok) return;
    } catch {
      /* ещё не поднялся */
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error(`dev-сервер не ответил за ${ms} мс: ${url}`);
}

async function settle(page: Page) {
  await page.waitForLoadState('networkidle').catch(() => {});
  await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]'), null, { timeout: 5000 }).catch(() => {});
  await page.waitForTimeout(150);
}

async function runStep(page: Page, step: string) {
  const i = step.indexOf('=');
  const [k, v] = i < 0 ? [step, ''] : [step.slice(0, i), step.slice(i + 1)];
  if (k === 'click') {
    const byRole = page.getByRole('button', { name: v }).or(page.getByRole('link', { name: v })).or(page.getByRole('menuitem', { name: v }));
    await (await byRole.count() ? byRole.first() : page.getByText(v, { exact: true }).first()).click();
  } else if (k === 'key') await page.keyboard.press(v);
  else if (k === 'focus') await page.locator(v).first().focus();
  else if (k === 'wait') await page.waitForTimeout(Number(v));
  else throw new Error(`неизвестный шаг: ${step}`);
  await settle(page);
}

async function main() {
  const args = process.argv.slice(2);
  const specs = (args.length ? args : DEFAULT_ROUTES).map(parse);
  mkdirSync(outDir, { recursive: true });

  let server: ChildProcess | undefined;
  let base = process.env.SHOTS_URL;
  if (!base) {
    base = `http://localhost:${PORT}`;
    server = spawn(join(root, 'node_modules/.bin/vite'), ['--port', String(PORT), '--strictPort'], {
      cwd: root,
      env: { ...process.env, VITE_MOCK: '1' },
      stdio: 'ignore',
    });
    await waitServer(base);
  }

  const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', headless: true });
  const problems: string[] = [];
  try {
    for (const theme of ['light', 'dark'] as const) {
      const ctx = await browser.newContext({ viewport: { width: 1366, height: 768 }, deviceScaleFactor: 1, colorScheme: theme });
      await ctx.addInitScript((t) => localStorage.setItem('theme', t), theme);
      const page = await ctx.newPage();
      page.on('pageerror', (e) => problems.push(`[${theme}] ошибка JS: ${e.message}`));
      page.on('console', (m) => m.type() === 'error' && problems.push(`[${theme}] console.error: ${m.text()}`));
      for (const s of specs) {
        await page.goto(base + s.path);
        await settle(page);
        for (const step of s.steps) await runStep(page, step);
        const overflow = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
        if (overflow) problems.push(`[${theme}] ${s.name}: у страницы горизонтальный скролл`);
        const file = join(outDir, `${s.name}-${theme}.png`);
        await page.screenshot({ path: file });
        console.log(file);
      }
      await ctx.close();
    }
  } finally {
    await browser.close();
    server?.kill();
  }
  if (problems.length) {
    console.log('\nЗамечания:');
    for (const p of [...new Set(problems)]) console.log(`  ${p}`);
  }
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
