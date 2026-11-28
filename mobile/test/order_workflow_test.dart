import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:vyruchi/features/demo/demo_api.dart';
import 'package:vyruchi/features/demo/order_editor.dart';
import 'package:vyruchi/features/demo/order_screen.dart';
import 'package:vyruchi/features/orders/domain/order_draft.dart';

import 'support/demo_widgets.dart';

const _locationChannel = MethodChannel('flutter.baseflow.com/geolocator');

void main() {
  testWidgets('order draft retries uncertain results with the same key', (
    tester,
  ) async {
    final requests = <http.Request>[];
    final api = DemoApi(
      client: MockClient((request) async {
        requests.add(request);
        return switch (requests.length) {
          1 => jsonResponse({'title': 'Конфликт ключа запроса'}, 409),
          2 => jsonResponse({'title': 'Временный сбой'}, 503),
          _ => jsonResponse({'id': demoOrderId}, 201),
        };
      }),
    );
    addTearDown(api.close);
    Json? result;
    await launchDemo(
      tester,
      Scaffold(
        body: Builder(
          builder: (context) => FilledButton(
            onPressed: () async {
              result = await Navigator.of(context).push<Json>(
                MaterialPageRoute(
                  builder: (_) => OrderEditor(
                    api: api,
                    me: demoProfile('customer'),
                    draft: OrderDraft(
                      recipient: Recipient.closePerson,
                      address: 'Зелёный посёлок, Садовая, 2',
                      items: ['Молоко'],
                    ),
                  ),
                ),
              );
            },
            child: const Text('Заказать'),
          ),
        ),
      ),
    );
    await press(tester, 'Заказать');
    expect(find.text('Для близкого · Лидия'), findsOneWidget);
    await press(tester, 'Для близкого · Лидия');
    await press(tester, 'Для себя');
    await press(tester, '2 часа');
    await press(tester, '4 часа');
    await press(tester, '0,5 кг');
    await press(tester, '1 кг');
    await press(tester, 'Можно выбрать замену');

    await typeValue(tester, 'Адрес доставки', ' ');
    await typeValue(tester, 'Список покупок', '\n  ');
    await typeValue(tester, 'Максимум на продукты', '0');
    await typeValue(tester, 'Награда помощнику', 'x');
    await press(tester, 'Проверить поручение');
    expect(find.text('Укажите адрес'), findsOneWidget);
    expect(
      find.text('Добавьте от 1 до 30 покупок до 100 знаков каждая'),
      findsOneWidget,
    );
    expect(find.text('Укажите сумму до 1 500 ₽'), findsOneWidget);
    expect(find.text('Укажите сумму или 0'), findsOneWidget);
    expect(requests, isEmpty);

    await typeValue(tester, 'Адрес доставки', ' Зелёный посёлок, Садовая, 2 ');
    await typeValue(tester, 'Список покупок', ' Молоко \n \n Хлеб ');
    await typeValue(tester, 'Максимум на продукты', '800');
    await typeValue(tester, 'Награда помощнику', '100');
    await press(tester, 'Проверить поручение');
    expect(find.text('Конфликт ключа запроса'), findsOneWidget);
    await typeValue(tester, 'Максимум на продукты', '800,50');
    await press(tester, 'Проверить поручение');
    expect(find.text('Временный сбой'), findsOneWidget);
    await press(tester, 'Проверить поручение');
    expect(result, {'id': demoOrderId});
    expect(requests, hasLength(3));
    expect(
      requests[0].headers['idempotency-key'],
      isNot(requests[1].headers['idempotency-key']),
    );
    expect(
      requests[1].headers['idempotency-key'],
      requests[2].headers['idempotency-key'],
    );
    expect(requests[1].body, requests[2].body);
    expect(
      requestBody(requests.last),
      containsPair('recipient_id', customerId),
    );
    expect(requestBody(requests.last), containsPair('item_budget', 80050));
    expect(requestBody(requests.last), containsPair('weight_grams', 1000));
    expect(
      rows(requestBody(requests.last)['items']).map((item) => item['name']),
      ['Молоко', 'Хлеб'],
    );
  });

  testWidgets('customer can fund a draft and cancel with a full refund', (
    tester,
  ) async {
    final order = _OrderFixture('draft');
    addTearDown(order.api.close);
    await launchDemo(tester, order.screen('customer'));
    await press(tester, 'К демо-оплате');
    expect(find.text('Ждёт предоплату'), findsOneWidget);
    await press(tester, 'Подтвердить демо-оплату');
    expect(find.text('Ищем помощника'), findsOneWidget);
    await press(tester, 'Отменить поручение');
    expect(find.text('Поручение закрыто'), findsOneWidget);
    expect(find.text('Возврат заказчику'), findsOneWidget);
    expect(order.actions, ['checkout', 'fund', 'cancel']);
    expect(order.delivery['refund'], 115000);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('helper buys, attaches photos and hands over the order by code', (
    tester,
  ) async {
    final order = _OrderFixture('claimed');
    addTearDown(order.api.close);
    var allowed = false;
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(_locationChannel, (call) async {
      return switch (call.method) {
        'checkPermission' || 'requestPermission' => allowed ? 2 : 1,
        'getCurrentPosition' => {'latitude': 55.413912, 'longitude': 37.386128},
        _ => throw StateError('Unexpected location call ${call.method}'),
      };
    });
    addTearDown(
      () => messenger.setMockMethodCallHandler(_locationChannel, null),
    );

    await launchDemo(tester, order.screen('helper'));
    await press(tester, 'Начать покупки');
    expect(find.text('Можно заменить'), findsOneWidget);
    expect(find.text('Без замены'), findsOneWidget);
    await press(tester, 'Молоко');
    await press(tester, 'Хлеб');
    await press(tester, 'Хлеб');
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, 'Указать сумму по чеку'),
          )
          .onPressed,
      isNull,
    );
    await press(tester, 'Хлеб');
    await press(tester, 'Добавить фото чека');
    await press(tester, 'Использовать демо-фото');
    expect(order.uploads, ['receipt']);
    await press(tester, 'Указать сумму по чеку');
    await typeValue(tester, 'Сумма по чеку, ₽', '1800');
    await press(tester, 'Продолжить');
    expect(
      find.text('Укажите сумму в пределах лимита покупок.'),
      findsOneWidget,
    );
    await press(tester, 'Указать сумму по чеку');
    await press(tester, 'Продолжить');
    await press(tester, 'Привязать чек');
    expect(order.delivery['actual'], 87000);

    await press(tester, 'Выехать к получателю');
    expect(find.text('Помощник пока не поделился местом.'), findsOneWidget);
    await press(tester, 'Сообщить о задержке');
    expect(find.text('Помощник сообщил, что задерживается.'), findsOneWidget);
    await press(tester, 'Показать примерное место');
    await press(tester, 'Разрешить');
    expect(
      find.text('Разрешите геопозицию в настройках приложения или браузера.'),
      findsOneWidget,
    );
    allowed = true;
    await press(tester, 'Показать примерное место');
    await press(tester, 'Разрешить');
    expect(
      find.text('Примерное место видно участникам этого поручения.'),
      findsOneWidget,
    );
    expect(order.position!['latitude'], closeTo(55.413333, .00001));
    await press(tester, 'Выключить показ геопозиции');
    expect(order.position, isNull);

    await press(tester, 'Я на месте');
    await press(tester, 'Добавить фото покупок');
    await press(tester, 'Использовать демо-фото');
    expect(order.uploads, ['receipt', 'delivery']);
    await press(tester, 'Передать на фотосверку');

    await launchDemo(tester, order.screen('recipient'));
    expect(find.text('Сверьте каждую покупку'), findsOneWidget);
    await press(tester, 'Чек из магазина');
    await press(tester, 'Фото доставленных покупок');
    expect(find.bySemanticsLabel('Фото доставленных покупок'), findsWidgets);
    await press(tester, 'Молоко');
    await press(tester, 'Хлеб');
    await press(tester, 'Всё на месте');
    expect(order.checks, [0, 1]);
    final issueCode = find.text('Показать код получения');
    await tester.ensureVisible(issueCode);
    await tester.tap(issueCode);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.widgetWithText(SelectableText, '123456'), findsOneWidget);
    await press(tester, 'Готово');

    await launchDemo(tester, order.screen('helper'));
    await press(tester, 'Ввести код получения');
    await press(tester, 'Подтвердить');
    expect(find.text('Заполните поле'), findsOneWidget);
    await typeValue(tester, 'Код из шести цифр', '123456');
    await press(tester, 'Подтвердить');
    expect(find.text('Расчёт завершён'), findsOneWidget);
    expect(find.text('1020 ₽'), findsOneWidget);
    expect(find.text('130 ₽'), findsOneWidget);
    await press(tester, 'История поручения');
    await tester.pump(const Duration(seconds: 7));
    await tester.pumpAndSettle();

    await launchDemo(tester, order.screen('recipient'));
    expect(find.text('Обновить запасы после приёмки'), findsOneWidget);
    final selected = find.widgetWithText(CheckboxListTile, 'Молоко');
    await pressFinder(tester, selected);
    await pressFinder(tester, selected);
    await pressFinder(tester, selected);
    await press(tester, 'Добавить выбранное на полку');
    expect(order.replenished, [0]);
    expect(
      find.text('Выбранные продукты отмечены на семейной полке.'),
      findsOneWidget,
    );
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('dispute shows its reason and moderator can return the reward', (
    tester,
  ) async {
    final order = _OrderFixture('bought');
    addTearDown(order.api.close);
    order.delivery['actual'] = 87000;
    order.failReads = true;
    await launchDemo(tester, order.screen('recipient'));
    expect(find.text('Связь потеряна'), findsOneWidget);
    order.failReads = false;
    await pressFinder(tester, find.byTooltip('Обновить поручение'));
    await press(tester, 'Нужна ручная проверка');
    await press(tester, 'Назад');
    expect(order.actions, isEmpty);
    await press(tester, 'Нужна ручная проверка');
    await typeValue(tester, 'Что нужно проверить?', ' Не хватает хлеба ');
    await press(tester, 'Открыть спор');
    expect(find.text('Не хватает хлеба'), findsOneWidget);

    await launchDemo(tester, order.screen('moderator'));
    expect(find.text('Подтвердить расходы и награду'), findsOneWidget);
    await press(tester, 'Вернуть остаток и награду заказчику');
    expect(find.text('Расчёт завершён'), findsOneWidget);
    expect(order.actions, ['dispute', 'resolve-refund']);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

class _OrderFixture {
  _OrderFixture(this.status) {
    api = DemoApi(client: MockClient((request) async => respond(request)));
  }

  late final DemoApi api;
  String status;
  bool failReads = false;
  int version = 1;
  Json? position;
  List<dynamic>? replenished;
  List<dynamic>? checks;
  final delivery = <String, dynamic>{};
  final actions = <String>[];
  final uploads = <String>[];
  final events = <Json>[];

  Json get view => {
    'id': demoOrderId,
    'customer_id': customerId,
    'recipient_id': recipientId,
    'helper_id': demoHelperId,
    'payment_id': 'demo-payment',
    'status': status,
    'version': version,
    'items': demoItems,
    'address': 'Зелёный посёлок, Садовая, 2',
    'window_end': demoDate,
    'item_budget': 100000,
    'reward': 15000,
    'fee': 0,
    'total': 115000,
    'delivery': delivery,
    'events': events,
  };

  Widget screen(String role) => OrderScreen(
    key: ValueKey(role),
    api: api,
    id: demoOrderId,
    me: demoProfile(role),
  );

  void transition(String action, String next) {
    actions.add(action);
    status = next;
    version++;
    events.add({'action': action, 'status': next, 'at': demoDate});
  }

  http.Response respond(http.Request request) {
    final path = request.url.path;
    if (request.method == 'GET') {
      if (path == demoPath) {
        return failReads
            ? jsonResponse({'title': 'Связь потеряна'}, 503)
            : jsonResponse(view);
      }
      if (path == '$demoPath/tracking') {
        return jsonResponse({
          'status': status,
          'delayed': delivery['delayed'],
          'route': demoRoute(),
          if (position != null) 'position': position,
        });
      }
      if (path.startsWith('$demoPath/evidence/')) {
        final kind = request.url.pathSegments.last;
        return http.Response.bytes(
          File('assets/demo/$kind.jpg').readAsBytesSync(),
          200,
        );
      }
    }

    if (path.startsWith('$demoPath/evidence/') && request.method == 'PUT') {
      expect(request.headers['x-order-version'], '$version');
      expect(request.headers['idempotency-key'], isNotEmpty);
      expect(request.bodyBytes, isNotEmpty);
      final kind = request.url.pathSegments.last;
      uploads.add(kind);
      delivery[kind == 'receipt' ? 'receipt_photo' : 'photo'] = true;
      version++;
      return jsonResponse(view);
    }

    final data = requestBody(request);
    if (path == '$demoPath/checkout') {
      expect(data['version'], version);
      expect(request.headers['idempotency-key'], isNotEmpty);
      transition('checkout', 'awaiting_payment');
      return jsonResponse({'order': view});
    }
    if (path == '/api/v1/demo/payments/demo-payment/confirm') {
      expect(request.headers['idempotency-key'], isNotEmpty);
      transition('fund', 'open');
      return jsonResponse({'order': view});
    }
    if (path == '$demoPath/code') return jsonResponse({'code': '123456'});
    if (path == '$demoPath/replenish') {
      replenished = data['items'] as List<dynamic>;
      return http.Response('', 204);
    }

    expect(path, startsWith('$demoPath/actions/'));
    expect(data['version'], version);
    expect(request.headers['idempotency-key'], isNotEmpty);
    final action = request.url.pathSegments.last;
    switch (action) {
      case 'cancel':
        delivery['refund'] = 115000;
        transition(action, 'cancelled');
      case 'start-shopping':
        transition(action, 'shopping');
      case 'receipt':
        delivery['actual'] = data['actual'];
        expect(data['reference'], 'DEMO-100000');
        transition(action, 'bought');
      case 'start-delivery':
        transition(action, 'delivering');
      case 'delay':
        delivery['delayed'] = true;
        transition(action, 'delivering');
      case 'position':
        position = {...data, 'at': demoDate};
      case 'stop-position':
        position = null;
      case 'arrive':
        transition(action, 'arrived');
      case 'submit-review':
        transition(action, 'reviewing');
      case 'accept-review':
        checks = data['checks'] as List<dynamic>;
        transition(action, 'accepted');
      case 'confirm-delivery':
        expect(data['code'], '123456');
        delivery.addAll({'payout': 102000, 'refund': 13000});
        transition(action, 'completed');
      case 'dispute':
        delivery['problem'] = data['reason'];
        transition(action, 'disputed');
      case 'resolve-refund':
        delivery.addAll({'payout': 87000, 'refund': 28000});
        transition(action, 'completed');
      default:
        throw StateError('Unexpected order action $action');
    }
    return jsonResponse(view);
  }
}
