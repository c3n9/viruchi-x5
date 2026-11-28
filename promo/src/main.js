import '@fontsource-variable/manrope'
import './styles/site.css'
import { alternatives, formatMoney, paymentOutcome, routes } from './scenarios.js'

const find = selector => document.querySelector(selector)

function textElement(tag, text) {
  const element = document.createElement(tag)
  element.textContent = text
  return element
}

function wireChoice(name, render) {
  const control = find(`[data-control="${name}"]`)
  control.addEventListener('change', ({ target }) => {
    if (target instanceof HTMLInputElement && target.checked) render(target.value)
  })
  render(control.querySelector('input:checked').value)
  const fallback = find(`[data-fallback="${name}"]`)
  if (fallback) fallback.hidden = true
  control.hidden = false
}

wireChoice('payment', state => {
  const payment = paymentOutcome(state)
  find('[data-payment-label]').textContent = payment.title
  find('[data-payment-note]').textContent = payment.note
  find('[data-payment-rows]').replaceChildren(...payment.rows.map(([name, amount]) => {
    const row = document.createElement('div')
    row.append(textElement('dt', name), textElement('dd', formatMoney(amount)))
    return row
  }))
})

wireChoice('route', role => {
  const route = routes[role]
  find('[data-route-title]').textContent = route.title
  find('[data-route-text]').textContent = route.description
  find('[data-route-stops]').replaceChildren(...route.stops.map(text => textElement('li', text)))
  find('#map-description').textContent = route.mapText
  find('[data-map-base]').setAttribute('display', role === 'helper' ? 'inline' : 'none')
  find('[data-map-recipient]').setAttribute('display', role === 'recipient' ? 'inline' : 'none')
})

wireChoice('compare', state => {
  find('[data-compare-title]').textContent = alternatives[state].title
  find('[data-compare-text]').textContent = alternatives[state].description
})
