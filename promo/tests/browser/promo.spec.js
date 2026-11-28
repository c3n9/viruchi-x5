import { expect, test } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'

const anchors = ['home', 'problem', 'audience', 'compare', 'how-it-works', 'route', 'payment', 'helper', 'inventory', 'trust', 'retail', 'app', 'engineering', 'start']

for (const width of [320, 390, 768, 1440]) {
  test(`loads every section and fits at ${width}px`, async ({ page }) => {
    const problems = []
    page.on('pageerror', error => problems.push(error.message))
    page.on('response', response => {
      if (response.status() >= 400) problems.push(`${response.status()} ${response.url()}`)
    })
    await page.setViewportSize({ width, height: 920 })
    await page.goto('./')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(/Доставки нет\?.*Выручит сосед/s)
    await expect(page.locator('.hero')).toContainText('коттеджных посёлков')
    await expect(page.locator('.hero')).toContainText('создайте заявку для себя или попросите близкого оформить её за вас')
    await page.evaluate(() => document.fonts.ready)
    const headlineLines = await page.locator('h1').evaluate(title => title.clientHeight / Number.parseFloat(getComputedStyle(title).lineHeight))
    expect(headlineLines).toBeLessThan(2.05)
    for (const anchor of anchors) await expect(page.locator(`#${anchor}`)).toHaveCount(1)
    await page.getByRole('contentinfo').scrollIntoViewIfNeeded()
    const broken = await page.locator('img').evaluateAll(async images => {
      await Promise.allSettled(images.map(image => image.decode()))
      return images.filter(image => !image.naturalWidth).map(image => image.currentSrc)
    })
    expect(broken).toEqual([])
    const artOverlapsCopy = await page.locator('.role-card img').evaluateAll(images => images.some(image => {
      const picture = image.getBoundingClientRect()
      const copy = image.previousElementSibling.getBoundingClientRect()
      return picture.left < copy.right && picture.right > copy.left && picture.top < copy.bottom && picture.bottom > copy.top
    }))
    expect(artOverlapsCopy).toBe(false)
    expect(problems).toEqual([])
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
    await expect(page.locator('[data-control="payment"]')).toBeVisible()
  })
}

test('switches roles, final calculations and the purchase comparison', async ({ page }) => {
  await page.goto('./')
  const route = page.locator('#route')
  await expect(route.getByRole('listitem')).toHaveCount(3)
  await route.getByRole('radio', { name: 'Ожидающий' }).check()
  await expect(route.getByRole('listitem')).toHaveCount(1)
  await expect(route.getByRole('heading', { name: 'Только ваше поручение' })).toBeVisible()
  await expect(route.locator('[data-map-base]')).toHaveAttribute('display', 'none')

  const payment = page.locator('#payment')
  await expect(payment.locator('.ledger')).toContainText(/1\s020\s₽/u)
  const current = payment.getByRole('radio', { name: 'Всё получено' })
  await current.focus()
  await page.keyboard.press('ArrowRight')
  await expect(payment.getByRole('radio', { name: 'Есть спор' })).toBeChecked()
  await expect(payment.locator('.ledger')).toContainText('В резерве до решения')
  await expect(payment.locator('.ledger dd').first()).toHaveText(/1\s150\s₽/u)
  await payment.getByRole('radio', { name: 'Без отклика' }).check()
  await expect(payment.locator('.ledger dd').last()).toHaveText(/1\s150\s₽/u)

  const compare = page.locator('#compare')
  await expect(compare.getByRole('radio', { name: 'Доставки нет' })).toBeChecked()
  await expect(compare.getByRole('heading', { name: 'Попросить соседа о покупке' })).toBeVisible()
  await compare.getByRole('radio', { name: 'Небольшой список' }).check()
  await expect(compare.getByRole('heading', { name: 'Соседское поручение' })).toBeVisible()
  await compare.getByRole('radio', { name: 'Нужно срочно' }).check()
  await expect(compare.getByRole('heading', { name: 'Курьер или самостоятельная покупка' })).toBeVisible()
})

test('the core story remains readable without JavaScript', async ({ browser, baseURL }) => {
  const page = await browser.newPage({ javaScriptEnabled: false, baseURL })
  await page.goto('./')
  await expect(page.getByText(/При споре 1 150 ₽ остаются в резерве/)).toBeVisible()
  await expect(page.locator('[data-control="payment"]')).toBeHidden()
  await expect(page.locator('#compare').getByRole('heading', { name: 'Попросить соседа о покупке' })).toBeVisible()
  await expect(page.locator('#compare')).toContainText('создайте заявку сами или через близкого')
  await expect(page.locator('#route').getByRole('listitem')).toHaveCount(3)
  await expect(page.getByRole('link', { name: 'Как это работает', exact: true })).toBeVisible()
  await page.close()
})

test('accessibility scan in the default and dispute/recipient states', async ({ page }) => {
  await page.goto('./')
  const check = async () => {
    const { violations } = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
      .analyze()
    expect(violations.map(({ id, nodes }) => ({ id, elements: nodes.map(node => node.target) }))).toEqual([])
  }
  await check()
  await page.getByRole('radio', { name: 'Есть спор' }).check()
  await page.getByRole('radio', { name: 'Ожидающий' }).check()
  await check()
})
