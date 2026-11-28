import { expect, test } from '@playwright/test'
import { mkdir, readFile } from 'node:fs/promises'
import { resolve } from 'node:path'
import { randomUUID } from 'node:crypto'

const captureDir = process.env.VYRUCHI_APP_SCREENSHOTS
const verifyTiles = process.env.VYRUCHI_VERIFY_TILES === '1'

test('три доставки с отдельными картами, фотосверкой и расчётами', async ({ page, request }) => {
  const send = async (method, path, { token, key, data, version, status } = {}) => {
    const response = await request.fetch('/api/v1' + path, {
      method,
      data,
      headers: {
        ...(token ? { Authorization: 'Bearer ' + token } : {}),
        ...(key ? { 'Idempotency-Key': key } : {}),
        ...(version ? { 'X-Order-Version': String(version) } : {}),
      },
    })
    if (status) {
      expect(response.status(), path + ' ' + await response.text()).toBe(status)
      return
    }
    if (!response.ok()) throw new Error(path + ' ' + response.status() + ' ' + await response.text())
    if (response.headers()['content-type']?.startsWith('image/')) return response.body()
    return response.status() === 204 ? null : response.json()
  }
  const login = async (profile) =>
    (await send('POST', '/auth/demo-login', { data: { profile } })).access_token
  const customer = await login('customer')
  const helper = await login('helper')
  const recipient = await login('recipient')
  const outsider = await login('helper-2')
  const moderator = await login('moderator')
  const me = await send('GET', '/me', { token: customer })
  const ids = []
  const run = randomUUID()
  const state = new Map()
  const actors = [customer, recipient, customer]
  const baseShelf = '/shelves/' + me.recipient_id
  const bytes = {
    receipt: await readFile(new URL('../../../mobile/assets/demo/receipt.jpg', import.meta.url)),
    delivery: await readFile(new URL('../../../mobile/assets/demo/delivery.jpg', import.meta.url)),
  }
  const now = Date.now()
  const opts = (token, key, data) => ({ token, key, data })
  const pathOf = id => '/orders/' + id
  const active = async () => (await send('GET', '/routes/active', { token: helper })).stops.map(stop => stop.order_id)
  const act = async (id, token, action, data = {}, key = action) => {
    const updated = await send('POST', pathOf(id) + '/actions/' + action,
      opts(token, key, { version: state.get(id).version, ...data }))
    state.set(id, updated)
    return updated
  }
  const photo = async (id, kind) => {
    const updated = await send('PUT', pathOf(id) + '/evidence/' + kind,
      { token: helper, key: 'three-' + kind, data: bytes[kind], version: state.get(id).version })
    state.set(id, updated)
  }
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
      state.set(order.id, await send('POST', orderPath + '/claim', opts(helper, 'map-claim', { version: 3, advance_consent: true })))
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

    const orderOfDelivery = await active()
    expect(orderOfDelivery).toHaveLength(3)
    expect(orderOfDelivery).toEqual(expect.arrayContaining(ids))
    await send('GET', pathOf(ids[0]) + '/tracking', { token: recipient, status: 404 })
    await send('GET', pathOf(ids[1]) + '/tracking', { token: outsider, status: 404 })

    const share = await send('POST', '/shelves/invitations', { token: recipient, data: { member: me.id, food: 'view' } })
    await send('POST', '/shelves/invitations/' + share.id + '/accept', { token: customer, data: {} })
    const beforeRevoke = await send('GET', '/shelves', { token: customer })
    expect(JSON.stringify(beforeRevoke)).toContain(me.recipient_id)
    await send('DELETE', '/shelves/shares/' + me.id + '?category=food', { token: recipient })
    await send('PUT', baseShelf + '/items', { token: customer, status: 403,
      data: { name: 'Запас ' + run, category: 'food', status: 'running_low', version: 0 } })
    expect(JSON.stringify(await send('GET', '/shelves', { token: customer }))).not.toContain(me.recipient_id)

    for (const [i, id] of ids.entries()) {
      await act(id, helper, 'start-shopping')
      await photo(id, 'receipt')
      await act(id, helper, 'receipt', { actual: 87000 + i * 1000, reference: 'E2E-' + run + '-' + i })
      await act(id, helper, 'start-delivery')
    }
    await act(ids[1], helper, 'delay')
    const inbox = await send('GET', '/notices', { token: recipient })
    expect(inbox.items).toContainEqual(expect.objectContaining({ order_id: ids[1], title: 'Помощник сообщил о задержке' }))
    const visibleOrders = inbox.items.map(notice => notice.order_id)
    expect(visibleOrders).not.toContain(ids[0])
    expect(visibleOrders).not.toContain(ids[2])

    for (const [stop, id] of orderOfDelivery.entries()) {
      const i = ids.indexOf(id)
      const receiver = actors[i]
      const path = pathOf(id)
      const single = await send('GET', path + '/tracking', { token: receiver })
      expect(single.route.stops.map(item => item.order_id)).toEqual([id])
      await act(id, helper, 'arrive')
      expect(await active()).toEqual(orderOfDelivery.slice(stop + 1))
      await photo(id, 'delivery')
      await act(id, helper, 'submit-review')
      expect((await send('GET', path + '/evidence/delivery', { token: receiver })).length).toBeGreaterThan(0)
      await send('GET', path + '/evidence/delivery', { token: outsider, status: 404 })
      if (i === 1) {
        const dispute = await act(id, receiver, 'dispute', { reason: 'Уточнить содержимое пакета' })
        expect(dispute).toMatchObject({ status: 'disputed', delivery: { payout: 0, refund: 0 } })
        expect(await active()).toEqual(orderOfDelivery.slice(stop + 1))
        continue
      }
      const accepted = await act(id, receiver, 'accept-review', { checks: [0] })
      expect(accepted).toMatchObject({ status: 'accepted', delivery: { payout: 0, refund: 0 } })
      const { code } = await send('POST', path + '/code', { token: receiver, data: {} })
      expect(code).toMatch(/^\d{6}$/)
      const key = 'three-confirm'
      const settled = await act(id, helper, 'confirm-delivery', { code }, key)
      expect(settled).toMatchObject({ status: 'completed',
        delivery: { payout: 102000 + i * 1000, refund: 13000 - i * 1000 } })
      const retried = await send('POST', path + '/actions/confirm-delivery', opts(helper, key, { version: accepted.version, code }))
      expect(retried).toEqual(settled)
    }
    expect(await active()).toEqual([])
    const stillReserved = await send('GET', pathOf(ids[1]), { token: recipient })
    expect(stillReserved).toMatchObject({ status: 'disputed', delivery: { payout: 0, refund: 0 } })
    expect(await act(ids[1], moderator, 'resolve-refund')).toMatchObject({
      status: 'completed', delivery: { payout: 88000, refund: 27000 },
    })
    const customerNotices = await send('GET', '/notices', { token: customer })
    expect(customerNotices.items.filter(notice => ids.includes(notice.order_id) && notice.title === 'Демо-расчёт завершён'))
      .toHaveLength(3)
  } finally {
    for (const id of ids) {
      const path = '/orders/' + id
      const order = await send('GET', path, { token: customer })
      if (['open', 'claimed'].includes(order.status)) {
        await send('POST', path + '/actions/cancel', opts(customer, 'map-cleanup', { version: order.version }))
      }
    }
  }
})
