import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:vyruchi/app/vyruchi_app.dart';
import 'package:vyruchi/features/orders/domain/order_draft.dart';
import 'package:vyruchi/main.dart' as entrypoint;

void main() {
  testWidgets('application entry point opens the home screen', (tester) async {
    entrypoint.main();
    await tester.pumpAndSettle();
    expect(find.text('Создать заявку'), findsOneWidget);
  });

  test('draft owns its cleaned list and rejects an empty address', () {
    final products = [' Молоко ', ''];
    final draft = OrderDraft(
      recipient: Recipient.self,
      address: ' Лесная улица, 12 ',
      items: products,
    );
    products.clear();
    expect(draft.address, 'Лесная улица, 12');
    expect(draft.items, ['Молоко']);
    expect(
      () =>
          OrderDraft(recipient: Recipient.self, address: ' ', items: ['Хлеб']),
      throwsArgumentError,
    );
  });

  for (final recipient in Recipient.values) {
    testWidgets('creates and reopens a draft for $recipient', (tester) async {
      await launch(tester);
      await tap(tester, 'Создать заявку');
      expect(find.text('Кого выручим?'), findsOneWidget);
      if (recipient == Recipient.closePerson) {
        await tap(tester, 'Для близкого');
        expect(find.textContaining('Валентина'), findsOneWidget);
      }
      await tap(tester, 'Далее: список покупок');
      await tester.enterText(
        find.byKey(const ValueKey('new-product')),
        'Яблоки · 1 кг',
      );
      await tap(tester, 'Добавить продукт');
      expect(find.text('Яблоки · 1 кг'), findsOneWidget);
      await tap(tester, 'Сохранить черновик');
      expect(find.text('Черновик сохранён'), findsOneWidget);
      expect(
        find.text(recipient == Recipient.self ? 'Для себя' : 'Для близкого'),
        findsOneWidget,
      );
      expect(find.text('Яблоки · 1 кг'), findsOneWidget);
      await tap(tester, 'На главную');
      await tap(tester, 'Открыть черновик');
      expect(find.text('Яблоки · 1 кг'), findsOneWidget);
    });
  }

  testWidgets('validates the address and rejects an empty shopping list', (
    tester,
  ) async {
    await launch(tester);
    await tap(tester, 'Создать заявку');
    final address = find.byKey(const ValueKey('delivery-address'));
    await tester.enterText(address, ' ');
    await tap(tester, 'Далее: список покупок');
    expect(find.text('Укажите адрес.'), findsOneWidget);
    await tester.enterText(address, 'Вымышленный адрес, 1');
    await tap(tester, 'Далее: список покупок');
    await tester.tap(find.byTooltip('Убрать Молоко · 1 л'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Убрать Хлеб · 1 шт.'));
    await tester.pumpAndSettle();
    await tap(tester, 'Сохранить черновик');
    expect(find.text('Добавьте хотя бы один продукт.'), findsOneWidget);
  });

  testWidgets('handles a narrow view with large system text', (tester) async {
    await launch(tester, width: 320, scale: 2);
    await tap(tester, 'Создать заявку');
    expect(find.text('Кого выручим?'), findsOneWidget);
    await tap(tester, 'Для близкого');
    await tap(tester, 'Далее: список покупок');
    expect(find.text('Что купить?'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

Future<void> launch(
  WidgetTester tester, {
  double width = 390,
  double scale = 1,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = Size(width, 844);
  tester.platformDispatcher.textScaleFactorTestValue = scale;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  await tester.pumpWidget(const VyruchiApp());
  await tester.pumpAndSettle();
}

Future<void> tap(WidgetTester tester, String text) async {
  final element = find.text(text);
  await tester.ensureVisible(element);
  await tester.tap(element);
  await tester.pumpAndSettle();
}
