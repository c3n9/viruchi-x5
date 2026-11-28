import '../domain/order_draft.dart';

class MemoryDraftRepository implements DraftRepository {
  OrderDraft? _draft;

  @override
  Future<OrderDraft?> load() async => _draft;

  @override
  Future<void> save(OrderDraft order) async {
    _draft = order;
  }
}
