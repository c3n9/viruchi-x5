# Промосайт «Выручи»

Статическая презентация на HTML, CSS и JavaScript. Маршрут, роли и оплата используют вымышленные данные. Сайт можно запустить отдельно от Go API.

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

В настройках **Pages → Build and deployment → Source** выберите **GitHub Actions**. Workflow **Промосайт** запускает проверки автоматически. Для публикации его запускают вручную на ветке `main`. Сборка перед публикацией получает базовый путь из настроек Pages. [Документация GitHub Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)

## Дизайн и данные

Палитра, логотип, герой с продуктами и иллюстрации взяты из утверждённого файла **X5 / Выручи** в Figma. Иллюстрации оптимизированы в WebP. Manrope поставляется локально из Fontsource по [лицензии SIL Open Font License](public/manrope-OFL.txt). Суммы сценариев лежат в [общей фикстуре](../docs/demo/scenarios.json). Снимки проверенной сборки хранятся в [`docs/screenshots/`](../docs/screenshots/README.md).
