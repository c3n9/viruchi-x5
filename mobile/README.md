# Мобильное приложение «Выручи»

Flutter 0.2.1 для Android, iOS и Web. В приложении можно приложить фото и чек, открыть карту, сверить покупки и подтвердить передачу. События доступны на вкладке «Уведомления». Фоновая доставка Android включается через Firebase Cloud Messaging. [Картография](../docs/design/cartography.md)

## Запустить Android

Установите Flutter 3.38.3, Android SDK и JDK 17 или 21. Из корня репозитория запустите API и базу.

```sh
docker compose up -d --build --wait
adb devices
adb reverse tcp:8080 tcp:8080
cd mobile
flutter pub get
flutter run -d <device-id>
```

Для установки тестовой сборки на подключённое устройство выполните команды из `mobile/`.

```sh
flutter build apk --debug
adb install -r build/app/outputs/flutter-apk/app-debug.apk
```

Для Android release используется отдельный ключ. Если в `mobile/android/key.properties` указаны `storeFile` (абсолютный путь или путь от `mobile/android`), `storePassword`, `keyAlias` и `keyPassword`, сборка использует этот ключ. Без файла получается APK без подписи. `key.properties` и файлы хранилищ ключей исключены из Git.

Адрес по умолчанию — `http://127.0.0.1:8080` через ADB reverse. Для Android Emulator без ADB reverse собирайте или запускайте с `--dart-define=VYRUCHI_API=http://10.0.2.2:8080`. Для удалённого сервера укажите HTTPS-адрес тем же параметром. HTTP разрешён только для локальной отладки через loopback и адрес эмулятора.

## Фоновые уведомления Android

1. В проекте Firebase зарегистрируйте приложение Android с идентификатором `ru.vyruchi.vyruchi`. Поместите выданный `google-services.json` в `mobile/android/app/`. Путь исключён из Git. Пересоберите и установите APK.
2. На Go API задайте `VYRUCHI_FCM_PROJECT` с ID того же проекта Firebase. Используйте Application Default Credentials с правом отправки FCM. При локальном запуске Go можно указать путь к файлу через `GOOGLE_APPLICATION_CREDENTIALS`. Для Compose используйте overlay ниже. Файл должен быть читаем пользователю API с UID 65532. Включённому push требуется PostgreSQL.
3. На устройстве или эмуляторе с сервисами Google Play откройте «Уведомления», включите «Уведомления Android» и подтвердите разрешение ОС. Сверните приложение. Из Web-демо под другой ролью измените статус поручения с участием выбранного профиля. Проверьте системную шторку и откройте уведомление.
4. Выключите уведомления или смените профиль и повторите смену статуса для прежнего профиля. Новые события доступны соответствующим ролям внутри приложения.

Команда из корня репозитория:

```sh
export VYRUCHI_FCM_PROJECT=your-project-id
export VYRUCHI_FCM_CREDENTIALS=/absolute/path/firebase-adc.json
docker compose -f compose.yaml -f compose.fcm.yaml up -d --build --wait
```

При ошибке доступа к файлу проверьте разрешения внутри контейнера командой `docker compose -f compose.yaml -f compose.fcm.yaml run --rm --no-deps --entrypoint sh api -c 'test -r "$GOOGLE_APPLICATION_CREDENTIALS"'`.

Системное уведомление содержит общий текст. Адрес, список, сумма, фото и код остаются внутри авторизованного сценария. После принудительной остановки приложения через настройки Android для возобновления FCM откройте приложение. Сборка без `google-services.json` поддерживает локальные уведомления в открытом приложении и штатную ленту событий. [Документация Firebase Android](https://firebase.google.com/docs/cloud-messaging/android/get-started) · [Серверные учётные данные FCM](https://firebase.google.com/docs/cloud-messaging/send/v1-api)

## Собрать iOS без подписи

На macOS установите Xcode, CocoaPods и Flutter 3.41.7. Минимальная версия iOS — 15. Выполните команды из папки `mobile`.

```sh
flutter pub get
flutter build ios --release --no-codesign --no-pub
```

Готовый пакет находится в `build/ios/iphoneos/Runner.app`. Для локального запуска используйте симулятор и тот же API на loopback.

## Запустить Web

После запуска Compose откройте [рабочее приложение](http://127.0.0.1:8080/#/demo). Чтобы обновить интерфейс без пересборки Docker, соберите Web локально и задайте `VYRUCHI_WEB_DIR` Go-серверу при запуске с `VYRUCHI_DATABASE_URL`. Web использует тот же origin, что и API.

```sh
cd mobile
flutter pub get
flutter build web --release --no-web-resources-cdn --no-wasm-dry-run
```

## Пройти демо

1. За Анну создайте поручение для себя или Лидии. Подтвердите тестовый платёж.
2. За Михаила или Олега найдите поручение, согласитесь на аванс, отметьте покупки и приложите чек. Начните доставку и отметьте прибытие. Добавьте фото покупок.
3. За получателя сверьте каждую позицию и получите код. За назначенного помощника введите этот код. В карточке появятся начисление и возврат.
4. За получателя отметьте выбранные доставленные товары на полке. В настройках полки можно выдать близкому отдельные права на продукты и лекарства или отозвать их.

Пример из демонстрации — предоплата 1 150 ₽, расходы 870 ₽ и награда 150 ₽. После передачи помощнику начислится 1 020 ₽, заказчику вернётся 130 ₽. Для спора переключитесь на профиль модератора. Используйте вымышленные данные.

## Структура и проверки

| Путь | Содержимое |
| --- | --- |
| `lib/app/` | Riverpod и GoRouter |
| `lib/core/` | Manrope, цвета и общие компоненты из дизайна |
| `lib/features/orders/` | Ввод и локальный черновик |
| `lib/features/demo/` | Клиент HTTP, сценарии заказа, карта, полка и уведомления |
| `tool/android-smoke.ps1` | Smoke-тест установленного APK через ADB |

[Команды тестов](../docs/testing.md) · [Экраны Figma](../docs/design/order-flow.md) · [OpenAPI](../docs/api/openapi.yaml) · [Снимки](../docs/screenshots/README.md)
