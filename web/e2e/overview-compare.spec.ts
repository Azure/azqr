import { expectAccessible, expect, test } from './fixtures'

test('overview shows the posture score and deltas, and links to compare', async ({ page, sessions }) => {
  await page.goto(`/sessions/${sessions.newer}`)
  await expect(page.getByText('Posture score', { exact: true })).toBeVisible()
  await expect(page.getByText('1 of 4 discovered resources have no findings')).toBeVisible()
  await expect(page.getByRole('link', { name: '+1 more since previous scan' }).first()).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('link', { name: /since previous scan/ }).first().click()
  await expect(page).toHaveURL(new RegExp(`/compare\\?.*source=${sessions.older}.*target=${sessions.newer}`))
  await expect(page.getByText('Recommendations added', { exact: true })).toBeVisible()
  await expectAccessible(page)
})

test('compare findings lists new and resolved findings', async ({ page, sessions }) => {
  await page.goto(`/compare?source=${sessions.older}&target=${sessions.newer}&section=findings`)
  await expect(page.getByRole('button', { name: 'Findings' })).toHaveAttribute('aria-pressed', 'true')
  const table = page.getByRole('table', { name: 'Finding changes' })
  await expect(table.getByRole('row')).toHaveCount(7)
  await expect(table.getByText('New', { exact: true })).toHaveCount(2)
  await expect(table.getByText('Resolved', { exact: true })).toHaveCount(1)
  await expect(table.getByText('Unchanged', { exact: true })).toHaveCount(3)
  await expectAccessible(page)
})
