import js from '@eslint/js'
import globals from 'globals'
import jsxA11y from 'eslint-plugin-jsx-a11y-x'
import reactHooks from 'eslint-plugin-react-hooks'
import tseslint from 'typescript-eslint'

export default tseslint.config(
  { ignores: ['node_modules', '../internal/webui/dist', 'src/api/schema.d.ts'] },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ['**/*.{ts,tsx}'],
    languageOptions: { ecmaVersion: 2022, globals: globals.browser },
    plugins: { 'react-hooks': reactHooks },
    rules: {
      'react-hooks/rules-of-hooks': 'error',
      'react-hooks/exhaustive-deps': 'warn',
    },
  },
  {
    // Playwright specs run in Node; a fixture's `use` callback is not a React hook.
    files: ['e2e/**/*.ts', 'playwright.config.ts'],
    languageOptions: { globals: globals.node },
    rules: { 'react-hooks/rules-of-hooks': 'off' },
  },
  {
    files: ['**/*.tsx'],
    ...jsxA11y.configs.recommended,
    settings: {
      // Check MUI components as the DOM elements they render; `component="a"` etc. is honoured too.
      'jsx-a11y-x': {
        polymorphicPropName: 'component',
        components: {
          Button: 'button',
          IconButton: 'button',
          Link: 'a',
          TextField: 'input',
          Table: 'table',
          TableRow: 'tr',
          TableCell: 'td',
          Typography: 'p',
        },
      },
    },
    rules: {
      ...jsxA11y.configs.recommended.rules,
      // React Router links navigate through `to` rather than `href`.
      'jsx-a11y-x/anchor-is-valid': ['error', { specialLink: ['to'] }],
    },
  },
)
