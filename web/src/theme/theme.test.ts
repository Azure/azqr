import { describe, expect, it } from 'vitest'
import { contrastRatio } from './contrast'
import { brand, tokens } from './theme'

const AA = 4.5

describe('theme contrast (WCAG AA)', () => {
  for (const mode of ['light', 'dark'] as const) {
    const t = tokens[mode]
    const surfaces = { background: t.background, paper: t.paper }

    for (const [surface, bg] of Object.entries(surfaces)) {
      it(`${mode}: text, secondary text and primary text on ${surface}`, () => {
        expect(contrastRatio(t.text, bg)).toBeGreaterThanOrEqual(AA)
        expect(contrastRatio(t.textSecondary, bg)).toBeGreaterThanOrEqual(AA)
        expect(contrastRatio(t.primary, bg)).toBeGreaterThanOrEqual(AA)
      })

      it(`${mode}: impact colours on ${surface}`, () => {
        for (const level of ['High', 'Medium', 'Low'] as const) {
          expect(contrastRatio(t.impact[level], bg), `${level} on ${surface}`).toBeGreaterThanOrEqual(AA)
        }
      })
    }

    it(`${mode}: primary button label on the primary colour`, () => {
      expect(contrastRatio(t.primaryText, t.primary)).toBeGreaterThanOrEqual(AA)
    })
  }

  it('primary action in light mode is the logo indigo with white text', () => {
    expect(tokens.light.primary).toBe(brand.indigo)
    expect(contrastRatio('#ffffff', brand.indigo)).toBeGreaterThan(6)
  })

  it('impact colours are not the brand pink', () => {
    for (const mode of ['light', 'dark'] as const) {
      expect(Object.values(tokens[mode].impact)).not.toContain(brand.pink)
    }
  })
})
