# Мобильное приложение «Выручи»

Заготовка Flutter 0.1.0 для Android, iOS и Web. В демо можно создать заявку для себя или близкого, изменить вымышленный адрес и список покупок, сохранить черновик и открыть его с главной. Черновик хранится в памяти до перезапуска. Для сценария используются вымышленные данные, сервер запускается отдельно.

## Запуск

Нужен Flutter 3.38.3 или новее. Выполните команды из `mobile/`.

```sh
flutter pub get
flutter run -d web-server
```

Для Android или iOS откройте эмулятор либо подключите устройство, затем выберите его с помощью `flutter devices` и запустите `flutter run -d <device-id>`. Сборка iOS требует macOS с Xcode.

```sh
dart format --output=none --set-exit-if-changed lib test
flutter analyze
flutter test
flutter build web --no-web-resources-cdn
flutter build apk --debug
```

## Структура

| Папка | Содержимое |
| --- | --- |
| `lib/app/` | Точки входа Riverpod и GoRouter |
| `lib/core/` | Тема Manrope, общие компоненты и размеры из Figma |
| `lib/features/orders/domain/` | Модель черновика и порт хранения |
| `lib/features/orders/application/` | Сохранение черновика и состояние экрана |
| `lib/features/orders/data/` | Локальный адаптер хранения |
| `lib/features/orders/presentation/` | Главная, форма, список и сохранённый черновик |

Первый сценарий использует макеты H01, O01 и O02 из файла X5. Экран черновика продолжает O04 на этапе до оплаты. Подключение Go API потребует адаптера для порта `DraftRepository` и согласованного контракта черновика. [Сопоставление с Figma](../docs/design/order-flow.md) · [OpenAPI Go-сервера](../docs/api/openapi.yaml)

[Снимки работающей Flutter Web сборки](../docs/screenshots/README.md#flutter-web) · [Лицензия шрифта Manrope](assets/fonts/OFL.txt)
