enum Recipient { self, closePerson }

class OrderDraft {
  OrderDraft({
    required this.recipient,
    required String address,
    required Iterable<String> items,
  }) : address = address.trim(),
       items = List.unmodifiable(
         items.map((item) => item.trim()).where((item) => item.isNotEmpty),
       ) {
    if (this.address.isEmpty || this.items.isEmpty) {
      throw ArgumentError('У черновика должны быть адрес и список покупок.');
    }
  }

  final Recipient recipient;
  final String address;
  final List<String> items;
}

abstract interface class DraftRepository {
  Future<OrderDraft?> load();
  Future<void> save(OrderDraft order);
}
