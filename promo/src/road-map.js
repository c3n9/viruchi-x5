import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import legs from '../../backend/internal/orders/infrastructure/demo_routes.json'

const mapNode = document.querySelector('[data-road-map]')
const distance = document.querySelector('[data-route-distance]')
const tiles = import.meta.env.VITE_VYRUCHI_TILE_TEMPLATE || 'https://tile.openstreetmap.org/{z}/{x}/{y}.png'

let map
let layer
let bounds
let role = 'helper'

function marker(point, label, text) {
  const icon = L.divIcon({
    className: 'road-pin',
    html: label,
    iconSize: [30, 30],
    iconAnchor: [15, 15],
  })
  return L.marker(point, { icon, keyboard: true, title: text }).bindTooltip(text)
}

function render() {
  const points = role === 'helper' ? [0, 1, 2, 3] : [0, 1]
  const route = points.slice(1).map((to, i) => legs.find(leg => leg.from === points[i] && leg.to === to))
  const road = L.polyline(route.flatMap(leg => leg.geometry), { color: '#125936', weight: 6, opacity: 0.95 })
  const pins = [
    marker(route[0].geometry[0], 'М', 'Магазин'),
    ...route.map((leg, i) => marker(leg.geometry.at(-1), String(i + 1), `Остановка ${i + 1}`)),
  ]
  layer?.remove()
  layer = L.layerGroup([road, ...pins]).addTo(map)
  bounds = road.getBounds()
  map.fitBounds(bounds, { padding: [34, 34], maxZoom: 16, animate: false })

  const metres = route.reduce((sum, leg) => sum + leg.distance_m, 0)
  const duration = route.reduce((sum, leg) => sum + leg.duration_s, 0)
  const km = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 }).format(metres / 1000)
  distance.textContent = `${km} км · около ${Math.ceil(duration / 60)} мин на автомобиле.`
}

function showMap() {
  mapNode.hidden = false
  document.querySelector('[data-map-fallback]').hidden = true
  map = L.map(mapNode, { scrollWheelZoom: false, attributionControl: false, zoomControl: false, fadeAnimation: false })
  const zoom = L.control.zoom({ zoomInTitle: 'Приблизить карту', zoomOutTitle: 'Отдалить карту' }).addTo(map)
  zoom.getContainer().querySelectorAll('a').forEach(control => control.setAttribute('aria-label', control.title))
  L.tileLayer(tiles, { maxZoom: 19 }).addTo(map)
  const reset = L.control({ position: 'topright' })
  reset.onAdd = () => {
    const button = L.DomUtil.create('button', 'road-reset')
    button.type = 'button'
    button.textContent = 'Весь маршрут'
    L.DomEvent.disableClickPropagation(button)
    button.addEventListener('click', () => map.fitBounds(bounds, { padding: [34, 34], maxZoom: 16, animate: false }))
    return button
  }
  reset.addTo(map)
  render()
}

const observer = new IntersectionObserver(entries => {
  if (!entries.some(entry => entry.isIntersecting)) return
  observer.disconnect()
  if (!map) showMap()
}, { rootMargin: '120px' })
observer.observe(document.querySelector('.route-panel'))

export function setMapRole(nextRole) {
  role = nextRole
  if (map) render()
  else if (role === 'recipient') showMap()
}
