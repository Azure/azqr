import { expectAccessible, expect, test } from './fixtures'

test('recommendations filter by several impacts, group and open the detail drawer', async ({ page, sessions }) => {
  await page.goto(`/sessions/${sessions.newer}/recommendations?view=findings`)
  const table = page.getByRole('table', { name: 'Recommendations' })
  const rows = table.getByRole('row', { name: /^Open details:/ })
  await expect(rows).toHaveCount(5)

  await page.getByRole('combobox', { name: /^Impact/ }).click()
  await page.getByRole('option', { name: /^High/ }).click()
  await page.getByRole('option', { name: /^Medium/ }).click()
  await page.keyboard.press('Escape')
  const chips = page.getByRole('group', { name: 'Active filters' })
  await expect(chips.getByText('Impact: High')).toBeVisible()
  await expect(chips.getByText('Impact: Medium')).toBeVisible()
  await expect(rows).toHaveCount(4)
  await expectAccessible(page)

  await chips.getByRole('button', { name: 'Clear all' }).click()
  await expect(chips).toHaveCount(0)
  await expect(rows).toHaveCount(5)

  await page.getByRole('button', { name: 'By recommendation' }).click()
  await expect(page).not.toHaveURL(/view=findings/)
  const grouped = page.getByRole('table', { name: 'Recommendations by recommendation' })
  await expect(grouped.getByRole('row', { name: /^Show impacted resources:/ })).toHaveCount(4)
  await expectAccessible(page)

  await grouped.getByRole('row', { name: /^Show impacted resources: Deploy virtual machines across availability zones/ }).click()
  await expect(page.getByRole('group', { name: 'Active filters' }).getByText('Recommendation: e2e-vm-zones')).toBeVisible()
  await expect(rows).toHaveCount(2)

  await rows.first().click()
  const detail = page.getByRole('region', { name: 'Recommendation detail' })
  await expect(detail).toBeVisible()
  await expect(detail.getByText('Deploy virtual machines across availability zones').first()).toBeVisible()
  await expectAccessible(page)
  await detail.getByRole('button', { name: 'Close detail' }).click()
  await expect(detail).toBeHidden()
})

test('resource detail shows Advisor, Defender and Policy results', async ({ page, sessions }) => {
  await page.goto(`/sessions/${sessions.newer}/recommendations?view=findings&search=vm-web`)
  await page.getByRole('table', { name: 'Recommendations' }).getByRole('link', { name: 'vm-web' }).first().click()
  await expect(page).toHaveURL(/\/resources\/detail\?resourceId=/)
  await expect(page.getByRole('heading', { name: 'vm-web' })).toBeVisible()
  await expect(page.getByRole('table', { name: 'Recommendations for this resource' }).getByRole('row')).toHaveCount(3)
  await expect(page.getByRole('table', { name: 'Advisor for this resource' })).toContainText('Right-size or shut down underutilized virtual machines')
  await expect(page.getByRole('table', { name: 'Defender for this resource' })).toContainText('Machines should have vulnerability findings resolved')
  await expect(page.getByRole('table', { name: 'Policy for this resource' })).toContainText('Require a tag on resources')
  await expectAccessible(page)
})
