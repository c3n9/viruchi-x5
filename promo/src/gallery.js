const files = import.meta.glob(['../../docs/screenshots/*.png', '!../../docs/screenshots/*-promo-*.png'], {
  eager: true,
  import: 'default',
  query: '?url',
})

const groups = {
  app: [
    ['11-web-order', 'Покупки для близкого', 'Flutter Web 0.2.1'],
    ['21-web-map-helper', 'Три остановки помощника', 'Flutter Web 0.2.1'],
    ['22-web-map-recipient', 'Маршрут одного получателя', 'Flutter Web 0.2.1'],
    ['14-web-review', 'Сверка чека и покупок', 'Flutter Web 0.2.1'],
    ['15-web-settlement', 'Выплата и возврат остатка', 'Flutter Web 0.2.1'],
    ['16-web-shelf', 'Пополнение семейной полки', 'Flutter Web 0.2.1'],
    ['17-web-inbox', 'Уведомления получателя', 'Flutter Web 0.2.1'],
    ['13-web-tracking', 'Сообщение о задержке', 'Flutter Web 0.2.1'],
    ['20-web-evidence', 'Открытое фото покупки', 'Flutter Web 0.2.0'],
    ['18-android-orders', 'Список поручений', 'Android 0.2.1'],
    ['19-android-funded', 'Демо-оплата на телефоне', 'Android 0.2.1'],
    ['23-android-map', 'Дорожная карта на телефоне', 'Android 0.2.1'],
    ['12-web-funded', 'Предоплата и поиск помощника', 'Flutter Web 0.2.1'],
    ['24-ios-home', 'Главная приложения', 'iOS 0.2.1 · симулятор'],
  ],
  x5: [
    ['25-x5-usage-summary', 'Сводка расхода токенов', 'Чек X5 и журнал Codex'],
    ['06-x5-codex-widget', 'Карточка учёта Codex', 'Адаптер X5 0.3.0'],
    ['07-x5-codex-receipt', 'Чек по проекту', 'Адаптер X5 0.3.0'],
  ],
  archive: [
    ['01-home', 'Стартовый экран', 'Flutter Web 0.1.0'],
    ['02-create-order', 'Выбор получателя', 'Flutter Web 0.1.0'],
    ['03-mobile-shopping-list', 'Список покупок', 'Flutter Web 0.1.0'],
    ['04-mobile-draft', 'Локальный черновик', 'Flutter Web 0.1.0'],
  ],
}

const gallery = document.querySelector('[data-gallery]')
const track = gallery.querySelector('.gallery-track')
const filters = gallery.querySelectorAll('[data-gallery-filter]')
const prev = gallery.querySelector('[data-gallery-prev]')
const next = gallery.querySelector('[data-gallery-next]')
const dialog = document.querySelector('.gallery-dialog')
const dialogImage = dialog.querySelector('img')
const dialogCaption = dialog.querySelector('figcaption')
const dialogPrev = dialog.querySelector('[data-dialog-prev]')
const dialogNext = dialog.querySelector('[data-dialog-next]')

let shots = []
let index = 0
let opener

function show(indexToShow) {
  index = Math.min(shots.length - 1, Math.max(0, indexToShow))
  const [file, title, platform] = shots[index]
  dialogImage.src = files[`../../docs/screenshots/${file}.png`]
  dialogImage.alt = title
  dialogCaption.textContent = `${title} · ${platform} · ${index + 1} из ${shots.length}`
  dialogPrev.disabled = index === 0
  dialogNext.disabled = index === shots.length - 1
}

function updateControls() {
  prev.disabled = track.scrollLeft <= 2
  next.disabled = track.scrollLeft + track.clientWidth >= track.scrollWidth - 2
}

function render(group) {
  shots = groups[group]
  track.replaceChildren(...shots.map(([file, title, platform], i) => {
    const item = document.createElement('li')
    const button = document.createElement('button')
    const img = new Image()
    const label = document.createElement('strong')
    const meta = document.createElement('span')
    img.src = files[`../../docs/screenshots/${file}.png`]
    img.alt = ''
    img.loading = 'lazy'
    img.decoding = 'async'
    label.textContent = title
    meta.textContent = platform
    button.type = 'button'
    button.append(img, label, meta)
    button.addEventListener('click', () => {
      opener = button
      show(i)
      dialog.showModal()
    })
    item.append(button)
    return item
  }))
  track.scrollLeft = 0
  updateControls()
  filters.forEach(button => button.setAttribute('aria-pressed', String(button.dataset.galleryFilter === group)))
}

function slide(direction) {
  const step = track.firstElementChild.getBoundingClientRect().width + parseFloat(getComputedStyle(track).columnGap)
  const behavior = matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth'
  track.scrollBy({ left: direction * step, behavior })
}

filters.forEach(button => button.addEventListener('click', () => render(button.dataset.galleryFilter)))
prev.addEventListener('click', () => slide(-1))
next.addEventListener('click', () => slide(1))
track.addEventListener('scroll', updateControls, { passive: true })
new ResizeObserver(updateControls).observe(track)
dialogPrev.addEventListener('click', () => show(index - 1))
dialogNext.addEventListener('click', () => show(index + 1))
dialog.addEventListener('keydown', event => {
  if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
    event.preventDefault()
    show(index + (event.key === 'ArrowLeft' ? -1 : 1))
  }
})
dialog.addEventListener('close', () => opener?.focus())

gallery.hidden = false
render('app')
