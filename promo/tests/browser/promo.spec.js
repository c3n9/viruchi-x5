import { expect, test } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'

test.beforeEach(async ({ page }) => {
  if (process.env.VYRUCHI_VERIFY_TILES !== '1') {
    await page.route('https://tile.openstreetmap.org/**', route => route.fulfill({
      contentType: 'image/png',
      body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAACklEQVR4nGMAAQAABQABDQottAAAAABJRU5ErkJggg==', 'base64'),
    }))
  }
})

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
    const broken = await page.locator('img[src]').evaluateAll(async images => {
      for (const image of images) image.loading = 'eager'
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
  await route.scrollIntoViewIfNeeded()
  await expect(route.getByRole('listitem')).toHaveCount(3)
  const map = route.getByRole('region', { name: 'Дорожная карта OpenStreetMap' })
  await expect(map.locator('.road-pin')).toHaveCount(4)
  await expect(map.locator('.leaflet-overlay-pane path')).toHaveCount(1)
  await route.getByRole('radio', { name: 'Ожидающий' }).check()
  await expect(route.getByRole('listitem')).toHaveCount(1)
  await expect(route.getByRole('heading', { name: 'Только ваше поручение' })).toBeVisible()
  await expect(map.locator('.road-pin')).toHaveCount(2)
  await expect(map.locator('[title="Остановка 2"]')).toHaveCount(0)
  await expect(route.locator('figcaption')).toContainText('0,17 км')
  await map.getByRole('button', { name: 'Весь маршрут' }).click()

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


test('lists product screenshots and opens the gallery with keyboard navigation', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('./#app')
  const gallery = page.getByRole('list', { name: 'Снимки проекта' })
  await expect(page.getByRole('button', { name: 'Промосайт', exact: true })).toHaveCount(0)
  await expect(gallery.getByRole('listitem')).toHaveCount(14)
  await page.getByRole('button', { name: 'Дальше по ленте' }).click()
  await expect.poll(() => gallery.evaluate(el => el.scrollLeft)).toBeGreaterThan(0)
  const photo = gallery.getByRole('button', { name: /Три остановки помощника/ })
  await photo.click()
  const dialog = page.getByRole('dialog', { name: 'Просмотр снимков' })
  await expect(dialog.getByRole('img', { name: 'Три остановки помощника' })).toBeVisible()
  await page.keyboard.press('ArrowRight')
  await expect(dialog.getByRole('img', { name: 'Маршрут одного получателя' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(photo).toBeFocused()
  for (const [group, count] of [['Счётчик X5', 2], ['Архив', 4]]) {
    await page.getByRole('button', { name: group, exact: true }).click()
    await expect(gallery.getByRole('listitem')).toHaveCount(count)
    expect(await gallery.locator('img').evaluateAll(async images => {
      await Promise.allSettled(images.map(image => image.decode()))
      return images.every(image => image.naturalWidth > 0)
    })).toBe(true)
  }
})
