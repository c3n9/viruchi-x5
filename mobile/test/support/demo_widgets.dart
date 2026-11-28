import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:vyruchi/core/theme.dart';
import 'package:vyruchi/features/demo/demo_api.dart';

const demoOrderId = '10000000-0000-4000-8000-000000000001';
const demoHelperId = '00000000-0000-4000-8000-000000000005';
const demoDate = '2026-11-28T12:00:00Z';

const demoPath = '/api/v1/orders/$demoOrderId';

const demoItems = [
  {'name': 'Молоко', 'quantity': 1, 'unit': 'л', 'substitutions_allowed': true},
  {
    'name': 'Хлеб',
    'quantity': 1,
    'unit': 'шт.',
    'substitutions_allowed': false,
  },
];

Json demoProfile(String role) => {
  'role': role,
  'id': switch (role) {
    'helper' => demoHelperId,
    'recipient' => recipientId,
    'moderator' => '00000000-0000-4000-8000-000000000007',
    _ => customerId,
  },
  'recipient_id': recipientId,
  'address_id': '00000000-0000-4000-8000-000000000003',
  'store_id': '00000000-0000-4000-8000-000000000004',
};

Json demoRoute({int distance = 790, bool geometry = true}) => {
  'store': [55.416, 37.384],
  'stops': [
    {
      'order_id': demoOrderId,
      'point': [55.412, 37.388],
    },
  ],
  if (geometry)
    'path': {
      'geometry': [
        [55.416, 37.384],
        [55.414, 37.385],
        [55.412, 37.388],
      ],
      'distance_m': distance,
      'duration_s': 181,
    },
};

http.Response jsonResponse(Object data, [int status = 200]) => http.Response(
  jsonEncode(data),
  status,
  headers: {'content-type': 'application/json; charset=utf-8'},
);

Json requestBody(http.Request request) => jsonDecode(request.body) as Json;

Future<void> launchDemo(WidgetTester tester, Widget screen) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = const Size(460, 1550);
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(MaterialApp(theme: vyruchiTheme(), home: screen));
  await tester.pumpAndSettle();
}

Future<void> press(WidgetTester tester, String label) =>
    pressFinder(tester, find.text(label).last);

Future<void> pressFinder(WidgetTester tester, Finder target) async {
  await tester.ensureVisible(target);
  await tester.tap(target);
  await tester.pumpAndSettle();
}

Future<void> typeValue(WidgetTester tester, String label, String value) async {
  final field = find.widgetWithText(TextFormField, label);
  await tester.ensureVisible(field);
  await tester.enterText(field, value);
  await tester.pumpAndSettle();
}
