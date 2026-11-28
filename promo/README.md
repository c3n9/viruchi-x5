# Промосайт «Выручи»

Статическая презентация на HTML, CSS и JavaScript. Роли, адреса и суммы в демонстрации вымышлены. Маршрут проходит по дорожным отрезкам OSRM, а улицы загружаются с OpenStreetMap. Галерея показывает реальные кадры из сборок проекта. Сайт работает отдельно от Go API.

## Разработка и проверка

Запустите команды из папки `promo` с Node.js 22.12+.

```sh
npm ci
npm run dev
```

```sh
npm run lint
npm test
npm run build
npx playwright install chromium
npm run test:e2e
npm run preview
```

Vite использует `/viruchi-x5/` по умолчанию. Для другого адреса задайте переменную окружения `VYRUCHI_BASE` перед сборкой и предпросмотром. Для корня домена используйте `/`. Результат сборки находится в `dist/`.

## GitHub Pages

В проверенной публикации по адресу GitHub Pages отображался README репозитория. Интерактивная витрина появится там после переключения источника и запуска workflow. [Текущая страница проекта](https://c3n9.github.io/viruchi-x5/)

Один раз выберите **GitHub Actions** в **Settings → Pages → Build and deployment → Source**. Проверки workflow **Промосайт** работают независимо от настройки Pages. Для публикации запустите workflow вручную на ветке `main`. Задача `deploy` проверит источник, соберёт сайт для настроенного базового пути и проверит эту сборку перед загрузкой. [Настройки репозитория](https://github.com/c3n9/viruchi-x5/settings/pages) · [Документация GitHub Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)

## Дизайн и данные

Палитра, логотип, герой с продуктами и иллюстрации взяты из утверждённого файла **X5 / Выручи** в Figma. Иллюстрации оптимизированы в WebP. Manrope поставляется локально из Fontsource по [лицензии SIL Open Font License](public/manrope-OFL.txt). Суммы сценариев лежат в [общей фикстуре](../docs/demo/scenarios.json). Снимки проверенной сборки хранятся в [`docs/screenshots/`](../docs/screenshots/README.md).

## Галерея и карта

Галерея читает PNG приложения и счётчика из `docs/screenshots/`. Снимки самого промосайта встроены в [архив](../docs/screenshots/README.md#промосайт-и-виджет). Порядок, платформы и подписи заданы в `src/gallery.js`. Лента прокручивается свайпом и кнопками, полноэкранный просмотр поддерживает стрелки и Escape.

Карта загружает тайлы для видимого участка, отображает встроенный маршрут и меняет набор остановок при переключении роли. Источник геометрии совпадает с Go API. Для собственного сервера подложки задайте `VITE_VYRUCHI_TILE_TEMPLATE` перед сборкой. [Подготовка дорожных данных](../docs/design/cartography.md)
