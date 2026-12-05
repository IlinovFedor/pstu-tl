import js from '@eslint/js';
import globals from 'globals';
import reactHooks from 'eslint-plugin-react-hooks';
import tseslint from 'typescript-eslint';

// Литеральные цвета и дефолтная палитра Tailwind запрещены: только токены темы (ui-rules.md, «Тема»)
const palette =
  'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';
const colorBan = [
  `/(^|[\\s:'"\`])(bg|text|border|ring|outline|fill|stroke|divide|decoration|from|to|via|accent|caret)-(${palette})-\\d{2,3}/`,
  '/#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?([0-9a-fA-F]{2})?\\b(?![\\w-])/',
  '/\\brgba?\\(/',
  '/(^|\\s)(shadow|drop-shadow|bg-gradient|bg-linear|rounded-(md|lg|xl|2xl|3xl|full))(\\s|$)/',
];
const restricted = colorBan.flatMap((re) => [
  { selector: `Literal[value=${re}]`, message: 'Только токены темы: без HEX/rgb, дефолтной палитры, теней, градиентов и радиуса > 4px' },
  { selector: `TemplateElement[value.raw=${re}]`, message: 'Только токены темы: без HEX/rgb, дефолтной палитры, теней, градиентов и радиуса > 4px' },
]);

export default tseslint.config(
  { ignores: ['dist', 'src/routeTree.gen.ts', 'src/api/schema.d.ts', 'public/mockServiceWorker.js'] },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ['**/*.{ts,tsx,js}'],
    languageOptions: { ecmaVersion: 2023, globals: { ...globals.browser, ...globals.node } },
    plugins: { 'react-hooks': reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      // React Compiler не используется; TanStack Table/Virtual с ним несовместимы, это только информирование
      'react-hooks/incompatible-library': 'off',
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }],
      'no-restricted-syntax': ['error', ...restricted],
    },
  },
  {
    // моки, сид и тема могут то, что запрещено экранам
    files: ['src/mocks/**', 'scripts/**', 'eslint.config.js'],
    rules: { 'no-restricted-syntax': 'off' },
  },
);
