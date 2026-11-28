import { expect, test } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'

const captureDir = process.env.VYRUCHI_APP_SCREENSHOTS
const verifyTiles = process.env.VYRUCHI_VERIFY_TILES === '1'

test('карта показывает три остановки помощнику и одну получателю', async ({ page, request }) => {
  const send = async (method, path, { token, key, data } = {}) => {
    const response = await request.fetch('/api/v1' + path, {
      method,
      data,
      headers: {
        ...(token ? { Authorization: 'Bearer ' + token } : {}),
        ...(key ? { 'Idempotency-Key': key } : {}),
      },
    })
    expect(response.ok(), path + ' ' + await response.text()).toBeTruthy()
    return response.status() === 204 ? null : response.json()
  }
  const login = async (profile) =>
    (await send('POST', '/auth/demo-login', { data: { profile } })).access_token
  const customer = await login('customer')
  const helper = await login('helper')
  const recipient = await login('recipient')
  const me = await send('GET', '/me', { token: customer })
  const ids = []
  const now = Date.now()
  const opts = (token, key, data) => ({ token, key, data })
  const snapshot = () => page.locator('body').ariaSnapshot()
  const tap = async (locator) => {
    await expect(locator).toBeEnabled()
    await locator.evaluate((element) => element.click())
  }
  const choose = async (profile) => {
    await tap(page.getByRole('button', { name: /Демо-профиль/ }))
    await tap(page.getByRole('menuitem', { name: profile, exact: true }))
    await expect(page.getByRole('button', { name: new RegExp(profile) })).toBeEnabled()
  }
  const capture = async (filename) => {
    if (!captureDir) return
    await mkdir(captureDir, { recursive: true })
    await page.mouse.move(380, 100)
    await page.waitForTimeout(350)
    await page.screenshot({ path: resolve(captureDir, filename), animations: 'disabled' })
  }

  try {
    for (const [i, house] of [3, 2, 1].entries()) {
      const order = await send('POST', '/orders', opts(customer, null, {
        recipient_id: i === 1 ? me.recipient_id : me.id,
        address_id: me.address_id,
        store_id: me.store_id,
        address: 'Зелёный посёлок, Садовая, ' + house,
        items: [{ name: 'Молоко и хлеб', quantity: 1, unit: 'набор' }],
        item_budget: 100000,
        reward: 15000,
        weight_grams: 500,
        window_end: new Date(now + (110 + i) * 60000).toISOString(),
      }))
      ids.push(order.id)
      const orderPath = '/orders/' + order.id
      const { payment } = await send('POST', orderPath + '/checkout', opts(customer, 'map-checkout', { version: 1 }))
      await send('POST', '/demo/payments/' + payment.id + '/confirm', opts(customer, 'map-pay', {}))
      await send('POST', orderPath + '/claim', opts(helper, 'map-claim', { version: 3, advance_consent: true }))
    }

    await page.goto('/#/demo')
    const semantics = page.locator('flt-semantics-placeholder')
    await semantics.waitFor({ state: 'attached', timeout: 40_000 })
    await semantics.evaluate((element) => element.click())
    await expect(page.getByRole('button', { name: 'Новое поручение' })).toBeEnabled()
    await choose('Михаил · помощник')
    const liveTile = verifyTiles
      ? page.waitForResponse((response) => response.url().startsWith('https://tile.openstreetmap.org/') && response.ok())
      : null
    await tap(page.getByRole('tab', { name: 'Маршрут', exact: true }))
    await expect.poll(snapshot).toContain('Карта по дорогам OpenStreetMap')
    await expect.poll(snapshot).toContain('Остановка 3')
    await expect.poll(snapshot).toContain('По дорогам')
    if (liveTile) await liveTile
    await tap(page.getByRole('button', { name: 'Приблизить карту', exact: true }))
    await tap(page.getByRole('button', { name: 'Показать весь маршрут', exact: true }))
    await capture('21-web-map-helper.png')

    await choose('Лидия · получатель')
    await tap(page.getByRole('tab', { name: 'Маршрут', exact: true }))
    await expect.poll(snapshot).toContain('Карта по дорогам OpenStreetMap')
    await expect.poll(snapshot).toContain('Остановка 1')
    await expect.poll(snapshot).toContain('Садовая, 2')
    await expect.poll(snapshot).not.toContain('Остановка 2')
    const tracking = await send('GET', '/orders/' + ids[1] + '/tracking', { token: recipient })
    expect(tracking.route.stops.map((stop) => stop.order_id)).toEqual([ids[1]])
    await capture('22-web-map-recipient.png')
  } finally {
    for (const id of ids) {
      const path = '/orders/' + id
      const order = await send('GET', path, { token: customer })
      await send('POST', path + '/actions/cancel', opts(customer, 'map-cleanup', { version: order.version }))
    }
  }
})
