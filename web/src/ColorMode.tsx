import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { CssBaseline, ThemeProvider, useMediaQuery, type PaletteMode } from '@mui/material'
import { buildTheme } from './theme/theme'

interface ColorMode {
  mode: PaletteMode
  toggle: () => void
}

const ColorModeContext = createContext<ColorMode>({ mode: 'light', toggle: () => {} })

export const useColorMode = () => useContext(ColorModeContext)

const storageKey = 'azqr-color-mode'

function stored(): PaletteMode | undefined {
  try {
    const v = localStorage.getItem(storageKey)
    return v === 'light' || v === 'dark' ? v : undefined
  } catch {
    return undefined
  }
}

export function AppThemeProvider({ children }: { children: ReactNode }) {
  const prefersDark = useMediaQuery('(prefers-color-scheme: dark)')
  const [chosen, setChosen] = useState<PaletteMode | undefined>(stored)
  const mode: PaletteMode = chosen ?? (prefersDark ? 'dark' : 'light')

  useEffect(() => {
    document.documentElement.style.colorScheme = mode
  }, [mode])

  const value = useMemo<ColorMode>(
    () => ({
      mode,
      toggle: () => {
        const next = mode === 'dark' ? 'light' : 'dark'
        setChosen(next)
        try {
          localStorage.setItem(storageKey, next)
        } catch {
          // preference just isn't remembered
        }
      },
    }),
    [mode],
  )
  const theme = useMemo(() => buildTheme(mode), [mode])

  return (
    <ColorModeContext.Provider value={value}>
      <ThemeProvider theme={theme}>
        <CssBaseline />
        {children}
      </ThemeProvider>
    </ColorModeContext.Provider>
  )
}
