import { chromium, expect } from '@playwright/test'
import { readFile, writeFile } from 'node:fs/promises'
import { basename, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../../', import.meta.url))
const projectName = basename(root)
const preview = new URL(process.argv[2] ?? 'http://127.0.0.1')
if (!['127.0.0.1', '[::1]'].includes(preview.hostname) || preview.protocol !== 'http:' || !preview.port) {
  throw new Error('Укажите адрес локального предпросмотра X5 с портом')
}

const readmePath = resolve(root, 'README.md')
const readme = await readFile(readmePath, 'utf8')
const marker = /<!-- x5-status -->[\s\S]*?<!-- \/x5-status -->/
if (!marker.test(readme)) throw new Error('В README отсутствует блок статуса X5')

function parseInteger(text) {
  const value = Number(text.replace(/\s/gu, ''))
  if (!Number.isSafeInteger(value) || value < 0) throw new Error('Некорректный счётчик X5')
  return value
}

const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 962, height: 900 } })
  await page.goto(preview.href)
  const widget = page.locator('iframe[title="X5 Клуб"]')
  const frame = page.frameLocator('iframe[title="X5 Клуб"]')
  const project = frame.locator('#project-total')
  await expect(project).toContainText(projectName, { timeout: 30000 })
  await expect(frame.locator('#card svg')).toBeVisible()
  if (await frame.locator('#project-settings').getAttribute('open') !== null) {
    throw new Error('Перед съёмкой сверните настройки с локальным путём')
  }

  const summary = (await project.innerText()).trim()
  const match = summary.match(/^(.+?)\s*·\s*с\s*(\d{4}-\d{2}-\d{2})\s*·\s*([\d\s]+)\s*ток\.\s*·\s*пачек гречки:\s*([\d\s]+)$/u)
  if (!match || match[1].trim() !== projectName) throw new Error('Виджет не отфильтрован по текущему проекту')
  const tokens = parseInteger(match[3])
  const packs = parseInteger(match[4])
  if (Math.floor(tokens / 1000) !== packs) throw new Error('Количество пачек расходится с показанием виджета')
  const cardImage = await widget.screenshot()
  await expect(project).toHaveText(summary)

  await frame.getByRole('button', { name: 'Чек' }).click()
  const receipt = frame.locator('#receipt')
  await expect(receipt).toContainText('Всего по проекту', { timeout: 30000 })
  const checkText = await receipt.innerText()
  const checkTotal = checkText.match(/Всего по проекту:\s*([\d\s]+)\s*ток\./u)
  if (!checkText.includes('Проект: ' + projectName) || !checkTotal || parseInteger(checkTotal[1]) !== tokens) {
    throw new Error('Расход изменился при съёмке. Повторите команду, чтобы карточка и чек совпадали.')
  }
  const receiptImage = await widget.screenshot()

  const capturedAt = new Intl.DateTimeFormat('ru-RU', {
    dateStyle: 'long', timeStyle: 'short', timeZone: 'Europe/Moscow',
  }).format(new Date())
  const number = new Intl.NumberFormat('ru-RU')
  const status = [
    '<!-- x5-status -->',
    `**${capturedAt} МСК · ${number.format(tokens)} учтённых токенов · ${number.format(packs)} целых пачек гречки**`,
    '<!-- /x5-status -->',
  ].join('\n')
  const directory = resolve(root, 'docs/screenshots')
  await writeFile(resolve(directory, '06-x5-codex-widget.png'), cardImage)
  await writeFile(resolve(directory, '07-x5-codex-receipt.png'), receiptImage)
  const latest = await readFile(readmePath, 'utf8')
  if (!marker.test(latest)) throw new Error('Блок статуса X5 изменился во время съёмки')
  await writeFile(readmePath, latest.replace(marker, status), 'utf8')
  console.log(JSON.stringify({ capturedAt, tokens, packs }))
} finally {
  await browser.close()
}
