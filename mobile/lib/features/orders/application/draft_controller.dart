import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../domain/order_draft.dart';

final draftRepositoryProvider = Provider<DraftRepository>(
  (ref) =>
      throw StateError('Подключите DraftRepository при запуске приложения.'),
);

final draftProvider = AsyncNotifierProvider<DraftController, OrderDraft?>(
  DraftController.new,
);

class DraftController extends AsyncNotifier<OrderDraft?> {
  @override
  Future<OrderDraft?> build() => ref.watch(draftRepositoryProvider).load();

  Future<void> save(OrderDraft draft) async {
    await ref.read(draftRepositoryProvider).save(draft);
    state = AsyncData(draft);
  }
}
