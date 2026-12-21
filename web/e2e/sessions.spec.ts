import { expectAccessible, expect, test } from './fixtures'

test('sessions list sorts and opens the latest session', async ({ page, sessions }) => {
  const table = page.getByRole('table', { name: 'Sessions' })
  await expect(table.getByRole('row', { name: /^Open session/ })).toHaveCount(2)
  await expectAccessible(page)

  const started = table.getByRole('columnheader', { name: 'Started' })
  await started.getByRole('button', { name: 'Started' }).click()
  await expect(started).toHaveAttribute('aria-sort', 'ascending')
  await started.getByRole('button', { name: 'Started' }).click()
  await expect(started).toHaveAttribute('aria-sort', 'descending')
  await expect(page).toHaveURL(/sort=/)

  await table.getByRole('row', { name: /^Open session/ }).first().getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/sessions/${sessions.newer}$`))
})

test('a table row is reachable with Tab and opens with Enter', async ({ page }) => {
  const firstRow = page.getByRole('table', { name: 'Sessions' }).getByRole('row', { name: /^Open session/ }).first()
  await expect(firstRow).toBeVisible()
  for (let i = 0; i < 60; i++) {
    await page.keyboard.press('Tab')
    if (await firstRow.evaluate((el) => el === document.activeElement)) break
  }
  await expect(firstRow).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/sessions\/[0-9A-Z]+$/)
})
