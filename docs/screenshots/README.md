# Скриншоты «Выручи»

## Карта Flutter 0.2.1

Работающая сборка с API из Docker Compose на подложке OpenStreetMap. Снимки Chromium сделаны при размере окна 390 × 844. Снимок Android сделан с установленного APK на эмуляторе API 36, 1080 × 2400.

| Файл | Что видно |
| --- | --- |
| [21-web-map-helper.png](21-web-map-helper.png) | Маршрут помощника с магазином и тремя пронумерованными остановками |
| [22-web-map-recipient.png](22-web-map-recipient.png) | Отдельный путь от магазина к одному поручению получателя |
| [23-android-map.png](23-android-map.png) | Дорожный маршрут, остановка и управление масштабом на Android |

## Flutter Web

Работающая сборка 0.2.0 в Chromium с Go API и PostgreSQL/PostGIS. Размер окна 390 × 844. Все данные вымышлены.

| Файл | Что видно |
| --- | --- |
| [11-web-order.png](11-web-order.png) | Заявка для близкого со списком покупок |
| [12-web-funded.png](12-web-funded.png) | Поручение после демо-предоплаты |
| [13-web-tracking.png](13-web-tracking.png) | Маршрут помощника и сообщение о задержке |
| [14-web-review.png](14-web-review.png) | Чек, фото и сверка отдельных позиций |
| [15-web-settlement.png](15-web-settlement.png) | Начисление 1 020 ₽ и возврат 130 ₽ |
| [16-web-shelf.png](16-web-shelf.png) | Продуктовая полка после выборочного пополнения |
| [17-web-inbox.png](17-web-inbox.png) | Статусы поручения в уведомлениях получателя |
| [20-web-evidence.png](20-web-evidence.png) | Открытое фото из карточки получателя |

## Android

Установленный APK 0.2.0+2 на Pixel API 36, 1080 × 2400. Приложение обращается к Go API и PostGIS через ADB reverse.

| Файл | Что видно |
| --- | --- |
| [18-android-orders.png](18-android-orders.png) | Поручения и переключение демо-профилей |
| [19-android-funded.png](19-android-funded.png) | Созданное с Android поручение после демо-предоплаты |

## Архив Flutter Web 0.1.0

Сборка с локальным черновиком. Chromium, 390 × 844.

| Файл | Что видно |
| --- | --- |
| [01-home.png](01-home.png) | Главная и переход к заявке |
| [02-create-order.png](02-create-order.png) | Варианты «Для себя» и «Для близкого», вымышленный адрес |
| [03-mobile-shopping-list.png](03-mobile-shopping-list.png) | Список покупок после добавления продукта |
| [04-mobile-draft.png](04-mobile-draft.png) | Сохранённый черновик с получателем и списком |

## Промосайт и виджет

Снимки промосайта от 28 ноября 2026 года сделаны в Chromium из production-сборки Vite. Суммы на промосайте вымышлены. Виджет X5 0.3.0 использует журнал проекта `viruchi-x5`. Дата актуального снимка виджета указана в [корневом README](../../README.md#расход-codex-и-счётчик-x5).

| Файл | Что видно |
| --- | --- |
| [01-promo-desktop.png](01-promo-desktop.png) | Главный экран сайта · 1440 × 800 |
| [02-promo-mobile.png](02-promo-mobile.png) | Главный экран сайта · 390 × 844 |
| [03-promo-route-helper.png](03-promo-route-helper.png) | Схема маршрута с тремя остановками |
| [04-promo-route-recipient.png](04-promo-route-recipient.png) | Схема с одной остановкой для ожидающего |
| [05-promo-payment-dispute.png](05-promo-payment-dispute.png) | Демо-расчёт в состоянии открытого спора |
| [06-x5-codex-widget.png](06-x5-codex-widget.png) | Карточка X5 в локальном MCP Apps preview |
| [07-x5-codex-receipt.png](07-x5-codex-receipt.png) | Чек X5 в том же виджете |
| [08-promo-payment-success.png](08-promo-payment-success.png) | Демо-расчёт после подтверждения передачи |
| [09-promo-payment-no-helper.png](09-promo-payment-no-helper.png) | Демо-расчёт после закрытия поручения без отклика |
| [10-promo-no-courier.png](10-promo-no-courier.png) | Сценарий соседского поручения там, где доставки нет |

При добавлении рабочего экрана Flutter сохраняйте сюда снимок с вымышленными данными. Укажите платформу, размер, версию и сценарий, затем добавьте ссылку в README проекта.
