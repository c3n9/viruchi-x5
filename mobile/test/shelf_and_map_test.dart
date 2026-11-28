import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:vyruchi/features/demo/demo_api.dart';
import 'package:vyruchi/features/demo/road_map.dart';
import 'package:vyruchi/features/demo/shelf_screen.dart';
import 'package:vyruchi/features/demo/tracking_panel.dart';
import 'package:vyruchi/features/orders/domain/order_draft.dart';

import 'support/demo_widgets.dart';

void main() {
  testWidgets(
    'family shelf edits stock, handles invitations and revokes scopes',
    (tester) async {
      final calls = <http.Request>[];
      final api = DemoApi(
        client: MockClient((request) async {
          calls.add(request);
          return http.Response('', 204);
        }),
      );
      addTearDown(api.close);
      final drafts = <OrderDraft>[];
      final share = {'member': recipientId, 'food': 'edit', 'medicine': 'view'};
      final data = {
        'invitations': [
          {
            'id': 'incoming',
            'owner': recipientId,
            'access': {
              'member': customerId,
              'food': 'view',
              'medicine': 'view',
            },
          },
        ],
        'shelves': [
          {
            'owner': customerId,
            'own': true,
            'items': [
              {
                'id': 'milk',
                'name': 'Молоко',
                'category': 'food',
                'status': 'running_low',
                'author': customerId,
                'version': 2,
                'updated_at': demoDate,
              },
            ],
            'shares': [share],
            'pending': [
              {
                'access': share,
                'expires_at': DateTime.now()
                    .add(const Duration(days: 1))
                    .toIso8601String(),
              },
              {'access': share, 'expires_at': '2020-01-01T00:00:00Z'},
            ],
          },
          {
            'owner': recipientId,
            'own': false,
            'access': {'food': 'view'},
            'items': [
              {
                'id': 'bread',
                'name': 'Хлеб',
                'category': 'food',
                'status': 'out_of_stock',
                'version': 1,
              },
            ],
          },
        ],
      };

      Widget shelf(String role) => Scaffold(
        body: SingleChildScrollView(
          child: ShelfScreen(
            key: ValueKey(role),
            api: api,
            data: data,
            me: demoProfile(role),
            busy: false,
            run: (action) => action(),
            startShopping: (draft) async {
              drafts.add(draft);
            },
          ),
        ),
      );
      await launchDemo(tester, shelf('customer'));
      expect(find.text('Ждёт принятия'), findsOneWidget);
      expect(find.text('Полка · Лидия'), findsOneWidget);
      await press(tester, 'Принять приглашение');
      expect(calls.last.url.path, endsWith('/incoming/accept'));

      await pressFinder(
        tester,
        find.text('Собрать список из недостающего').first,
      );
      await pressFinder(
        tester,
        find.text('Собрать список из недостающего').last,
      );
      expect(drafts.map((draft) => draft.recipient), [
        Recipient.self,
        Recipient.closePerson,
      ]);
      expect(drafts.last.items, ['Хлеб']);

      await press(tester, 'Молоко');
      await press(tester, 'Заканчивается');
      await press(tester, 'Есть');
      await press(tester, 'Сохранить запас');
      expect(requestBody(calls.last), {
        'id': 'milk',
        'name': 'Молоко',
        'category': 'food',
        'status': 'in_stock',
        'version': 2,
      });

      await press(tester, 'Добавить запас');
      await press(tester, 'Сохранить запас');
      expect(find.text('Укажите название'), findsOneWidget);
      await typeValue(tester, 'Название', ' Яблоки ');
      await press(tester, 'Сохранить запас');
      expect(requestBody(calls.last), containsPair('name', 'Яблоки'));
      expect(requestBody(calls.last).containsKey('id'), isFalse);

      await press(tester, 'Настроить доступ');
      final dialog = find.byType(AlertDialog);
      final medicines = find.descendant(
        of: dialog,
        matching: find.widgetWithText(
          DropdownButtonFormField<String>,
          'Лекарства',
        ),
      );
      await pressFinder(tester, medicines);
      await press(tester, 'Редактирование');
      await press(tester, 'Пригласить');
      expect(requestBody(calls.last), {
        'member': recipientId,
        'food': 'view',
        'medicine': 'edit',
      });

      for (final control in [
        find.text('Отозвать').first,
        find.text('Отозвать').last,
      ]) {
        await pressFinder(tester, control);
        expect(calls.last.method, 'DELETE');
        expect(calls.last.url.queryParameters['category'], 'food');
      }

      await press(tester, 'Лекарства');
      expect(find.text('В этом разделе пока пусто.'), findsOneWidget);
      expect(find.text('Полка · Лидия'), findsNothing);
      expect(
        find.textContaining('Лекарства доступны для ручной отметки'),
        findsOneWidget,
      );
      await launchDemo(tester, shelf('helper'));
      expect(
        find.text('Полка доступна владельцу и приглашённым членам семьи.'),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'map groups identical stops and keeps shared position within the route view',
    (tester) async {
      expect(mapPoint([86, 37]), isNull);
      expect(mapPoint([55, double.nan]), isNull);
      expect(mapPoint(['55', 37]), isNull);
      final route = demoRoute(distance: 1250);
      route['stops'] = [
        ...rows(route['stops']),
        {
          'order_id': 'second',
          'point': [55.412, 37.388],
        },
      ];
      Widget map(Json route, [Object? shared]) => Scaffold(
        body: RoadMap(route: route, sharedPosition: mapPoint(shared)),
      );
      await launchDemo(tester, map(route, [55.414, 37.385]));
      expect(find.text('По дорогам · 1,3 км · около 3 мин'), findsOneWidget);
      expect(find.text('1·2'), findsOneWidget);
      expect(
        find.byWidgetPredicate(
          (widget) =>
              widget is Semantics &&
              widget.properties.label == 'Остановка 1, 2',
        ),
        findsOneWidget,
      );
      expect(
        find.byWidgetPredicate(
          (widget) =>
              widget is Semantics &&
              widget.properties.label == 'Примерное место помощника',
        ),
        findsOneWidget,
      );
      for (final label in [
        'Приблизить карту',
        'Отдалить карту',
        'Показать весь маршрут',
      ]) {
        await pressFinder(tester, find.byTooltip(label));
      }

      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await launchDemo(tester, map(demoRoute(geometry: false), [51.0, 26.0]));
      tester.view.physicalSize = const Size(320, 1550);
      await tester.pumpAndSettle();
      expect(find.text('Дорожный маршрут недоступен'), findsOneWidget);
      expect(
        find.text('Помощник поделился местом за пределами участка карты.'),
        findsOneWidget,
      );
      await launchDemo(tester, map({'stops': []}));
      expect(
        find.text('Маршрут появится после назначения помощника.'),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'tracking keeps roads on a temporary failure and clears them on revocation',
    (tester) async {
      var status = 200;
      final api = DemoApi(
        client: MockClient((request) async {
          expect(request.url.path, '$demoPath/tracking');
          return status != 200
              ? jsonResponse({'title': 'Нет карты'}, status)
              : jsonResponse({
                  'status': 'delivering',
                  'delayed': true,
                  'route': demoRoute(),
                  'position': {
                    'latitude': 55.414,
                    'longitude': 37.385,
                    'at': demoDate,
                  },
                });
        }),
      );
      addTearDown(api.close);
      await launchDemo(
        tester,
        Scaffold(
          body: TrackingPanel(
            order: {
              'id': demoOrderId,
              'status': 'delivering',
              'address': 'Садовая, 2',
            },
            api: api,
            helper: false,
          ),
        ),
      );
      expect(find.text('Ваша доставка'), findsOneWidget);
      expect(find.text('Помощник сообщил, что задерживается.'), findsOneWidget);
      expect(find.textContaining('Примерное место ·'), findsOneWidget);

      status = 503;
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();
      expect(find.byType(RoadMap), findsOneWidget);
      expect(find.textContaining('Не удалось обновить карту'), findsOneWidget);
      expect(find.textContaining('Примерное место ·'), findsNothing);

      status = 403;
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();
      expect(find.byType(RoadMap), findsNothing);
      expect(find.textContaining('Не удалось обновить карту'), findsOneWidget);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );
}
