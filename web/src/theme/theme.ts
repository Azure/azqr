import { createTheme, type Theme } from '@mui/material/styles'
import type { PaletteMode } from '@mui/material'

// Brand tokens from the azqr logo (docs/assets/icons/logo.svg). The gradient is for accents only;
// body text never sits on it.
export const brand = {
  pink: '#ec009f',
  purple: '#b01cb4',
  indigo: '#524ad6',
  blue: '#1767ec',
  sky: '#0073f5',
} as const

export const brandGradient = `linear-gradient(90deg, ${brand.pink}, ${brand.purple}, ${brand.indigo}, ${brand.blue}, ${brand.sky})`

export interface ModeTokens {
  background: string
  paper: string
  text: string
  textSecondary: string
  primary: string
  primaryText: string
  divider: string
  impact: { High: string; Medium: string; Low: string }
}

// Impact levels use their own semantic palette so they are never confused with the brand pink.
export const tokens: Record<PaletteMode, ModeTokens> = {
  light: {
    background: '#f6f6fb',
    paper: '#ffffff',
    text: '#1b1b2f',
    textSecondary: '#53536a',
    primary: brand.indigo,
    primaryText: '#ffffff',
    divider: '#d9d9e6',
    impact: { High: '#b42318', Medium: '#8a5300', Low: '#1d6b3a' },
  },
  dark: {
    background: '#0f1020',
    paper: '#181a30',
    text: '#ececf8',
    textSecondary: '#b4b4cc',
    primary: '#a29cff',
    primaryText: '#0f1020',
    divider: '#34365a',
    impact: { High: '#ff8f85', Medium: '#ffc46b', Low: '#7fdc9d' },
  },
}

export function buildTheme(mode: PaletteMode): Theme {
  const t = tokens[mode]
  return createTheme({
    palette: {
      mode,
      primary: { main: t.primary, contrastText: t.primaryText },
      background: { default: t.background, paper: t.paper },
      text: { primary: t.text, secondary: t.textSecondary },
      divider: t.divider,
      error: { main: t.impact.High },
      warning: { main: t.impact.Medium },
      success: { main: t.impact.Low },
    },
    shape: { borderRadius: 10 },
    typography: {
      fontFamily: '"Segoe UI", system-ui, -apple-system, "Helvetica Neue", Arial, sans-serif',
      h1: { fontSize: '1.75rem', fontWeight: 650 },
      h2: { fontSize: '1.35rem', fontWeight: 650 },
      h3: { fontSize: '1.1rem', fontWeight: 650 },
      button: { textTransform: 'none', fontWeight: 600 },
    },
    components: {
      MuiPaper: { styleOverrides: { root: { backgroundImage: 'none' } } },
      MuiLink: { defaultProps: { underline: 'hover' } },
      MuiTableCell: { styleOverrides: { head: { fontWeight: 650 } } },
    },
  })
}
