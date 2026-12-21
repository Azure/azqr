import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type Page } from '@playwright/test'
import { token } from './env'

const wcagTags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']

export interface SeededSessions {
  // older and newer are the two completed sessions of one scope the harness seeds.
  older: string
  newer: string
}

// expectAccessible fails the test on any axe violation of WCAG 2.2 AA on the current page.
export async function expectAccessible(page: Page) {
  const results = await new AxeBuilder({ page }).withTags(wcagTags).analyze()
  const summary = results.violations.map((v) => ({
    id: v.id,
    help: v.help,
    targets: v.nodes.map((n) => n.target.join(' ')),
  }))
  expect(summary).toEqual([])
}

export const test = base.extend<{ sessions: SeededSessions }>({
  page: async ({ page }, use) => {
    // The server exchanges the launch token for a cookie and redirects to the sessions list.
    await page.goto(`/?token=${token}`)
    await expect(page.getByRole('table', { name: 'Sessions' })).toBeVisible()
    await use(page)
  },
  sessions: async ({ request }, use) => {
    const resp = await request.get('/api/v1/sessions?sortBy=started_at&sortDesc=true', {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(resp.ok()).toBeTruthy()
    const body = (await resp.json()) as { items: { id: string }[] }
    expect(body.items).toHaveLength(2)
    await use({ newer: body.items[0].id, older: body.items[1].id })
  },
})

export { expect }
