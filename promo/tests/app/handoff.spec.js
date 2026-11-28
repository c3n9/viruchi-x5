import { expect, test } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'

const products = ['Молоко 1 л', 'Хлеб цельнозерновой', 'Яблоки 1 кг', 'Гречка 800 г', 'Яйца 10 шт.']
const captureDir = process.env.VYRUCHI_APP_SCREENSHOTS

test('заказ близкому, демо-расчёт, уведомления и пополнение полки', async ({ page }) => {
  const role = (kind, name) => page.getByRole(kind, { name, exact: typeof name === 'string' })
  const button = (name) => role('button', name)
  const input = (name) => role('textbox', name)
  const snap = () => page.locator('body').ariaSnapshot()
  const tap = async (target) => {
    await expect(target).toBeEnabled()
    await target.evaluate((element) => element.click())
  }
  const text = async (value) => expect.poll(snap).toContain(value)
  const capture = async (file) => {
    if (!captureDir) return
    await mkdir(captureDir, { recursive: true })
    await page.waitForTimeout(260)
    await page.screenshot({ path: resolve(captureDir, file), animations: 'disabled' })
  }
  const choose = async (field, value) => {
    await tap(button(field))
    await tap(role('menuitem', value))
  }
  const fill = (field, value) => expect(async () => {
    await field.click({ timeout: 1000 })
    await expect(field).toBeFocused({ timeout: 1000 })
    await field.fill(value, { timeout: 1000 })
    await expect(field).toHaveValue(value, { timeout: 1000 })
    await field.press('Tab', { timeout: 1000 })
    await expect(field).not.toBeFocused({ timeout: 1000 })
  }).toPass({ timeout: 10_000 })
  const back = () => tap(button('Назад').first())
  const photo = async (buttonName) => {
    await tap(button(buttonName))
    await tap(role('button', 'Использовать демо-фото')
      .or(page.getByLabel('Использовать демо-фото', { exact: true })).first())
  }

  await page.goto('/#/demo')
  const semantics = page.locator('flt-semantics-placeholder')
  await semantics.waitFor({ state: 'attached', timeout: 40_000 })
  await semantics.evaluate((element) => element.click())
  await tap(button('Новое поручение'))
  await choose(/^Для кого покупки/, 'Для близкого · Лидия')
  await fill(input(/^Список покупок/), products.join('\n'))
  await capture('11-web-order.png')
  await tap(button('Проверить поручение'))
  await tap(button('К демо-оплате'))
  await tap(button('Подтвердить демо-оплату'))
  await text('Ищем помощника')
  await capture('12-web-funded.png')
  await back()

  await choose(/^Демо-профиль/, 'Михаил · помощник')
  await tap(button('Принять поручение').last())
  await tap(button('Согласен на аванс'))
  await tap(button('Начать покупки'))
  for (const product of products) await tap(role('checkbox', new RegExp('^' + product.replace('.', '\\.'))))
  await photo('Добавить фото чека')
  await tap(button('Указать сумму по чеку'))
  await tap(button('Продолжить'))
  await tap(button('Привязать чек'))
  await tap(button('Выехать к получателю'))
  await tap(button('Сообщить о задержке'))
  await text('Помощник сообщил, что задерживается.')
  await capture('13-web-tracking.png')
  await tap(button('Я на месте'))
  await photo('Добавить фото покупок')
  await tap(button('Передать на фотосверку'))
  await text('Открыта фотосверка')
  await back()

  await choose(/^Демо-профиль/, 'Лидия · получатель')
  await tap(button('Открыть поручение').last())
  await text('Сверьте каждую покупку')
  await capture('14-web-review.png')
  for (const product of products) await tap(role('checkbox', new RegExp('^' + product.replace('.', '\\.'))))
  await tap(button('Всё на месте'))
  const issued = page.waitForResponse((response) =>
    response.url().endsWith('/code') && response.request().method() === 'POST' && response.ok())
  await tap(button('Показать код получения'))
  await text('Код получения')
  const { code } = await (await issued).json()
  expect(code).toMatch(/^\d{6}$/)
  await tap(button('Готово'))
  await back()

  await choose(/^Демо-профиль/, 'Михаил · помощник')
  await tap(button('Открыть поручение').last())
  await tap(button('Ввести код получения'))
  await fill(input(/^Код из шести цифр/), code)
  await button('Подтвердить').click()
  await text('Расчёт завершён')
  await text('1020 ₽')
  await text('130 ₽')
  await capture('15-web-settlement.png')
  await back()

  await choose(/^Демо-профиль/, 'Лидия · получатель')
  await tap(button('Открыть поручение').last())
  await tap(role('checkbox', products[0]))
  await tap(button('Добавить выбранное на полку'))
  await text('Выбранные продукты отмечены')
  await back()
  await tap(role('tab', 'Запасы'))
  await text('Молоко 1 л')
  await capture('16-web-shelf.png')
  await tap(role('tab', /Уведомления/))
  await text('Демо-расчёт завершён')
  await capture('17-web-inbox.png')
  await tap(button('Отметить прочитанными'))
  await expect(button('Отметить прочитанными')).toHaveCount(0)
})
