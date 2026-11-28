import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:vyruchi/features/demo/demo_api.dart';
import 'package:vyruchi/features/demo/demo_home.dart';

const _channel = MethodChannel('ru.vyruchi.vyruchi/notices');
const _installation = '00000000-0000-4000-8000-000000000100';
const _token = 'registration-token-from-android';

void main() {
  testWidgets(
    'binds opt-in to the current demo profile and removes it on opt-out',
    (tester) async {
      final changes = <String>[];
      final nativeChanges = <String?>[];
      final client = MockClient((request) async {
        final uri = request.url.path;
        final auth = request.headers['authorization'];
        if (uri.endsWith('/auth/demo-login')) {
          final profile = jsonDecode(request.body)['profile'];
          return _json({'access_token': profile});
        }
        if (uri.endsWith('/me')) {
          return _json({
            'role': auth == 'Bearer recipient' ? 'recipient' : 'customer',
          });
        }
        if (uri.endsWith('/notices/devices/$_installation')) {
          changes.add('${request.method} $auth');
          if (request.method == 'PUT') {
            expect(jsonDecode(request.body), {'token': _token});
          }
          return http.Response('', 204);
        }
        return _json({'items': []});
      });
      debugDefaultTargetPlatformOverride = TargetPlatform.android;
      final messenger = tester.binding.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(_channel, (call) async {
        switch (call.method) {
          case 'settings':
            return {
              'installation': _installation,
              'configured': true,
              'allowed': true,
            };
          case 'request':
            return true;
          case 'token':
            return _token;
          case 'profile':
            nativeChanges.add(call.arguments as String?);
            return null;
          default:
            fail('Unexpected Android method: ${call.method}');
        }
      });
      addTearDown(() {
        debugDefaultTargetPlatformOverride = null;
        messenger.setMockMethodCallHandler(_channel, null);
      });

      await tester.pumpWidget(
        MaterialApp(
          home: DemoHome(
            api: DemoApi(client: client),
            inboxRequest: 'initial',
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Новые события появятся здесь.'), findsOneWidget);
      await tester.tap(find.text('Уведомления Android'));
      await tester.pumpAndSettle();
      expect(changes, ['PUT Bearer customer']);
      expect(nativeChanges, ['customer']);

      await tester.tap(find.text('Анна · заказчик'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Лидия · получатель').last);
      await tester.pumpAndSettle();
      expect(changes, [
        'PUT Bearer customer',
        'DELETE Bearer customer',
        'PUT Bearer recipient',
      ]);
      expect(nativeChanges, ['customer', null, 'recipient']);

      await tester.tap(find.text('Уведомления'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Уведомления Android'));
      await tester.pumpAndSettle();
      expect(changes.last, 'DELETE Bearer recipient');
      expect(nativeChanges.last, isNull);
      await tester.pumpWidget(const SizedBox.shrink());
      debugDefaultTargetPlatformOverride = null;
    },
  );
}

http.Response _json(Map<String, dynamic> data) => http.Response(
  jsonEncode(data),
  200,
  headers: {'content-type': 'application/json; charset=utf-8'},
);
