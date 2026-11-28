import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:vyruchi/features/demo/demo_api.dart';
import 'package:vyruchi/features/demo/demo_home.dart';
import 'package:vyruchi/features/demo/order_editor.dart';
import 'package:vyruchi/features/demo/order_screen.dart';
import 'package:vyruchi/features/demo/road_map.dart';
import 'package:vyruchi/features/orders/domain/order_draft.dart';

import 'support/demo_widgets.dart';

const _noticesChannel = MethodChannel('ru.vyruchi.vyruchi/notices');

void main() {
  testWidgets(
    'dashboard assigns a nearby order and shows the correct map by role',
    (tester) async {
      _mockNotices(tester);
      final fixture = _DashboardFixture();
      await launchDemo(tester, DemoHome(api: fixture.api));
      await press(tester, 'Маршрут');
      expect(
        find.text('Маршрут появится, когда помощник примет поручение.'),
        findsOneWidget,
      );
      await press(tester, 'Анна · заказчик');
      await press(tester, 'Михаил · помощник');
      expect(find.text('Поручения рядом'), findsOneWidget);
      expect(find.textContaining('До 1000 ₽ на покупки'), findsOneWidget);

      await press(tester, 'Принять поручение');
      await press(tester, 'Назад');
      expect(fixture.claims, isEmpty);
      await press(tester, 'Принять поручение');
      await press(tester, 'Согласен на аванс');
      expect(fixture.claims, [
        {'version': 3, 'advance_consent': true},
      ]);
      expect(find.byType(OrderScreen), findsOneWidget);
      await pressFinder(tester, find.byType(BackButton));
      expect(find.text('Пока рядом нет оплаченных поручений.'), findsOneWidget);

      await press(tester, 'Маршрут');
      expect(find.byType(RoadMap), findsOneWidget);
      expect(find.text('Мой маршрут'), findsOneWidget);
      expect(find.text('Зелёный посёлок, Садовая, 2'), findsOneWidget);
      await press(tester, 'Открыть № 100000');
      expect(find.byType(OrderScreen), findsOneWidget);
      await pressFinder(tester, find.byType(BackButton));
      fixture.routeAvailable = false;
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();
      expect(find.textContaining('Остановки пройдены'), findsOneWidget);

      await press(tester, 'Михаил · помощник');
      await press(tester, 'Лидия · получатель');
      await press(tester, 'Маршрут');
      expect(find.text('Где покупки'), findsOneWidget);
      expect(find.text('Ваша доставка'), findsOneWidget);
      expect(find.byType(RoadMap), findsOneWidget);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets(
    'inbox shows recent events, can mark read and opens the correct destination',
    (tester) async {
      final native = _mockNotices(tester);
      final fixture = _DashboardFixture()..claimed = true;
      await launchDemo(
        tester,
        DemoHome(api: fixture.api, inboxRequest: 'initial'),
      );
      expect(find.text('Новые события появятся здесь.'), findsOneWidget);
      await press(tester, 'Уведомления Android');
      expect(native, contains('profile:customer'));
      fixture.notices.addAll([
        {
          'id': 'order-update',
          'title': 'Помощник назначен',
          'at': demoDate,
          'order_id': demoOrderId,
        },
        {
          'id': 'shelf-update',
          'title': 'Приглашение к семейной полке',
          'at': demoDate,
        },
      ]);
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();
      expect(native, containsAll(['show:order-update', 'show:shelf-update']));
      expect(find.text('Отметить прочитанными'), findsOneWidget);
      await press(tester, 'Отметить прочитанными');
      expect(fixture.read, isTrue);
      expect(find.text('Отметить прочитанными'), findsNothing);
      await press(tester, 'Помощник назначен');
      expect(find.byType(OrderScreen), findsOneWidget);
      await pressFinder(tester, find.byType(BackButton));
      await press(tester, 'Приглашение к семейной полке');
      expect(find.text('Семейная полка'), findsOneWidget);

      fixture.expire = true;
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();
      expect(
        find.text('Сессия завершилась. Обновите экран для повторного входа.'),
        findsOneWidget,
      );
      expect(find.text('Семейная полка'), findsNothing);
      fixture.expire = false;
      await pressFinder(tester, find.byTooltip('Обновить'));
      expect(find.text('Ваши поручения'), findsOneWidget);
      expect(
        find.text('Сессия завершилась. Обновите экран для повторного входа.'),
        findsNothing,
      );
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets('a new inbox launch opens notifications in the existing view', (
    tester,
  ) async {
    _mockNotices(tester);
    final fixture = _DashboardFixture();
    Future<void> open([String? request]) =>
        launchDemo(tester, DemoHome(api: fixture.api, inboxRequest: request));
    await open();
    expect(find.text('Ваши поручения'), findsOneWidget);
    await open('first-notification');
    expect(find.text('Новые события появятся здесь.'), findsOneWidget);
    await press(tester, 'Заказы');
    expect(find.text('Ваши поручения'), findsOneWidget);
    await press(tester, 'Новое поручение');
    expect(find.byType(OrderEditor), findsOneWidget);
    await open('next-notification');
    expect(find.text('Новые события появятся здесь.'), findsOneWidget);
    expect(find.byType(OrderEditor), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
    'draft handed off from the local form opens the editor and preserves its items',
    (tester) async {
      _mockNotices(tester);
      final fixture = _DashboardFixture();
      await launchDemo(
        tester,
        DemoHome(
          api: fixture.api,
          draft: OrderDraft(
            recipient: Recipient.closePerson,
            address: 'Зелёный посёлок, Садовая, 2',
            items: ['Манка'],
          ),
        ),
      );
      expect(find.text('Попросить о покупке'), findsOneWidget);
      expect(find.text('Манка'), findsOneWidget);
      await press(tester, 'Проверить поручение');
      expect(fixture.created, containsPair('recipient_id', recipientId));
      expect(find.byType(OrderScreen), findsOneWidget);
      await pressFinder(tester, find.byType(BackButton));
      expect(find.text('Ваши поручения'), findsOneWidget);
      await press(tester, 'Анна · заказчик');
      await press(tester, 'Модератор');
      expect(find.text('Открытых споров пока нет.'), findsOneWidget);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );
}

List<String> _mockNotices(WidgetTester tester) {
  final calls = <String>[];
  final messenger = tester.binding.defaultBinaryMessenger;
  messenger.setMockMethodCallHandler(_noticesChannel, (call) async {
    calls.add('${call.method}:${call.arguments}');
    return switch (call.method) {
      'settings' => {'configured': false, 'allowed': true},
      'request' => true,
      'profile' || 'show' => null,
      _ => throw StateError('Unexpected native call ${call.method}'),
    };
  });
  addTearDown(() => messenger.setMockMethodCallHandler(_noticesChannel, null));
  return calls;
}

class _DashboardFixture {
  _DashboardFixture() {
    api = DemoApi(client: MockClient((request) async => respond(request)));
  }

  late final DemoApi api;
  String profile = 'customer';
  bool claimed = false;
  bool routeAvailable = true;
  bool read = false;
  bool expire = false;
  Json? created;
  final claims = <Json>[];
  final notices = <Json>[];

  Json get order => {
    'id': demoOrderId,
    'status': claimed
        ? 'claimed'
        : created == null
        ? 'open'
        : 'draft',
    'version': claimed ? 4 : 3,
    'customer_id': customerId,
    'recipient_id': recipientId,
    if (claimed) 'helper_id': demoHelperId,
    'address': 'Зелёный посёлок, Садовая, 2',
    'window_end': demoDate,
    'items': demoItems,
    'item_budget': 100000,
    'reward': 15000,
    'total': 115000,
  };
  http.Response respond(http.Request request) {
    const root = '/api/v1';
    final path = request.url.path;
    switch (path) {
      case '$root/auth/demo-login':
        profile = requestBody(request)['profile'] as String;
        return jsonResponse({'access_token': profile});
      case '$root/me':
        return jsonResponse(demoProfile(profile));
      case '$root/orders':
        if (request.method == 'POST') {
          created = requestBody(request);
          return jsonResponse(order, 201);
        }
        if (expire) return jsonResponse({}, 401);
        return jsonResponse({
          'items': [
            if ((claimed || created != null) && profile != 'moderator') order,
          ],
        });
      case '$root/orders/nearby':
        return jsonResponse({
          'items': [if (!claimed) order],
        });
      case '$demoPath/claim':
        expect(request.headers['idempotency-key'], isNotEmpty);
        claims.add(requestBody(request));
        claimed = true;
        return jsonResponse(order);
      case demoPath:
        return jsonResponse(order);
      case '$root/shelves':
        return jsonResponse({'shelves': [], 'invitations': []});
      case '$root/notices':
        return jsonResponse({
          'items': [
            for (final notice in notices) {...notice, 'read': read},
          ],
        });
      case '$root/notices/read':
        read = true;
        return http.Response('', 204);
      case '$root/routes/active':
        return jsonResponse(routeAvailable ? demoRoute() : {'stops': []});
      case '$demoPath/tracking':
        return jsonResponse({'route': demoRoute(), 'status': order['status']});
      default:
        throw StateError('Unexpected ${request.method} $path');
    }
  }
}
