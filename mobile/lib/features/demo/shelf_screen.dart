import 'package:flutter/material.dart';

import '../../core/page_layout.dart';
import '../../core/theme.dart';
import '../orders/domain/order_draft.dart';
import 'demo_api.dart';

const _categories = {'food': 'Продукты', 'medicine': 'Лекарства'};
const _permissions = {
  '': 'Закрыто',
  'view': 'Просмотр',
  'edit': 'Редактирование',
};

class ShelfScreen extends StatefulWidget {
  const ShelfScreen({
    super.key,
    required this.api,
    required this.data,
    required this.run,
    required this.busy,
    required this.me,
    this.startShopping,
  });
  final DemoApi api;
  final Json data;
  final Json me;
  final bool busy;
  final Future<void> Function(Future<void> Function()) run;
  final Future<void> Function(OrderDraft)? startShopping;

  @override
  State<ShelfScreen> createState() => _ShelfScreenState();
}

class _ShelfScreenState extends State<ShelfScreen> {
  String _category = 'food';
  String get _member =>
      widget.me['id'] == customerId ? recipientId : customerId;

  Future<void> _stock(Json shelf, [Json? item]) async {
    final form = GlobalKey<FormState>();
    var name = item?['name'] as String? ?? '';
    var stock = item?['status'] as String? ?? 'unknown';
    final saved = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(item == null ? 'Добавить на полку' : name),
        content: Form(
          key: form,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (item == null) ...[
                TextFormField(
                  onChanged: (value) => name = value.trim(),
                  maxLength: 100,
                  decoration: const InputDecoration(labelText: 'Название'),
                  validator: (value) => value == null || value.trim().isEmpty
                      ? 'Укажите название'
                      : null,
                ),
                const SizedBox(height: 8),
              ],
              DropdownButtonFormField<String>(
                initialValue: stock,
                decoration: const InputDecoration(labelText: 'Запас'),
                items: [
                  for (final entry in stockStates.entries)
                    DropdownMenuItem(
                      value: entry.key,
                      child: Text(entry.value),
                    ),
                ],
                onChanged: (value) => stock = value!,
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Назад'),
          ),
          FilledButton(
            onPressed: () {
              if (form.currentState!.validate()) Navigator.pop(context, true);
            },
            child: const Text('Сохранить запас'),
          ),
        ],
      ),
    );
    if (saved != true || !mounted) return;
    final category = _category;
    await widget.run(() async {
      await widget.api.json(
        'PUT',
        '/shelves/${shelf['owner']}/items',
        body: {
          if (item != null) 'id': item['id'],
          'name': name,
          'category': category,
          'status': stock,
          'version': item?['version'] ?? 0,
        },
      );
    });
  }

  Future<void> _invite() async {
    var food = _category == 'food' ? 'view' : '';
    var medicine = _category == 'medicine' ? 'view' : '';
    final saved = await showDialog<bool>(
      context: context,
      builder: (context) => StatefulBuilder(
        builder: (context, update) => AlertDialog(
          title: Text('Доступ для ${ownerName(_member)}'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Text(
                'Доступ к каждому разделу выдаётся отдельно. Приглашение действует 24 часа.',
              ),
              const SizedBox(height: 12),
              _permission(
                'Продукты',
                food,
                (value) => update(() => food = value!),
              ),
              const SizedBox(height: 10),
              _permission(
                'Лекарства',
                medicine,
                (value) => update(() => medicine = value!),
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: const Text('Назад'),
            ),
            FilledButton(
              onPressed: food.isEmpty && medicine.isEmpty
                  ? null
                  : () => Navigator.pop(context, true),
              child: const Text('Пригласить'),
            ),
          ],
        ),
      ),
    );
    if (saved != true || !mounted) return;
    await widget.run(() async {
      await widget.api.json(
        'POST',
        '/shelves/invitations',
        body: {'member': _member, 'food': food, 'medicine': medicine},
      );
    });
  }

  Widget _permission(String label, String value, ValueChanged<String?> set) =>
      DropdownButtonFormField<String>(
        initialValue: value,
        decoration: InputDecoration(labelText: label),
        items: [
          for (final entry in _permissions.entries)
            DropdownMenuItem(value: entry.key, child: Text(entry.value)),
        ],
        onChanged: set,
      );

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final family = const {'customer', 'recipient'}.contains(widget.me['role']);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text('Семейная полка', style: theme.textTheme.headlineLarge),
        const SizedBox(height: 12),
        if (!family)
          const SectionCard(
            child: Text(
              'Полка доступна владельцу и приглашённым членам семьи.',
            ),
          ),
        if (family) ...[
          SegmentedButton<String>(
            segments: const [
              ButtonSegment(
                value: 'food',
                label: Text('Продукты'),
                icon: Icon(Icons.shopping_basket_outlined),
              ),
              ButtonSegment(
                value: 'medicine',
                label: Text('Лекарства'),
                icon: Icon(Icons.medication_outlined),
              ),
            ],
            selected: {_category},
            onSelectionChanged: (values) =>
                setState(() => _category = values.single),
          ),
          const SizedBox(height: 12),
          if (_category == 'medicine') ...[
            const SectionCard(
              color: VyruchiColors.warm,
              child: Text(
                'Личный учёт запасов. Лекарства доступны для ручной отметки на этой полке.',
              ),
            ),
            const SizedBox(height: 10),
          ],
          for (final invite in rows(widget.data['invitations'])) ...[
            SectionCard(
              color: VyruchiColors.lime,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    '${ownerName(invite['owner'])} приглашает к полке',
                    style: theme.textTheme.titleMedium,
                  ),
                  for (final category in _categories.entries)
                    if ((object(invite['access'])[category.key] as String? ??
                            '')
                        .isNotEmpty)
                      Text(
                        '${category.value} · ${_permissions[object(invite['access'])[category.key]]}',
                      ),
                  const SizedBox(height: 8),
                  FilledButton(
                    onPressed: widget.busy
                        ? null
                        : () => widget.run(() async {
                            await widget.api.json(
                              'POST',
                              '/shelves/invitations/${invite['id']}/accept',
                              body: {},
                            );
                          }),
                    child: const Text('Принять приглашение'),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 12),
          ],
          for (final shelf in rows(widget.data['shelves']))
            if (shelf['own'] == true ||
                (object(shelf['access'])[_category] as String? ?? '')
                    .isNotEmpty)
              _shelf(shelf, theme),
        ],
      ],
    );
  }

  Widget _shelf(Json shelf, ThemeData theme) {
    final own = shelf['own'] == true;
    final editable = own || object(shelf['access'])[_category] == 'edit';
    final items = rows(
      shelf['items'],
    ).where((item) => item['category'] == _category).toList();
    final suggested = _category == 'food'
        ? items
              .where(
                (item) => const {
                  'running_low',
                  'out_of_stock',
                }.contains(item['status']),
              )
              .toList()
        : <Json>[];
    final shares = rows(
      shelf['shares'],
    ).where((access) => (access[_category] as String? ?? '').isNotEmpty);
    final pending = rows(shelf['pending']).where((invite) {
      final expiresAt = DateTime.tryParse(
        invite['expires_at'] as String? ?? '',
      );
      return expiresAt?.isAfter(DateTime.now()) == true &&
          (object(invite['access'])[_category] as String? ?? '').isNotEmpty;
    });
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: SectionCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              own ? 'Моя полка' : 'Полка · ${ownerName(shelf['owner'])}',
              style: theme.textTheme.titleMedium,
            ),
            if (items.isEmpty)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 8),
                child: Text('В этом разделе пока пусто.'),
              ),
            for (final item in items)
              ListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(item['name'] as String),
                subtitle: Text(
                  [
                    stockStates[item['status']] ?? 'Неизвестно',
                    if (item['author'] != null)
                      '${ownerName(item['author'])} · ${dateTime(item['updated_at'])}',
                  ].join(' · '),
                ),
                trailing: editable ? const Icon(Icons.edit_outlined) : null,
                onTap: widget.busy || !editable
                    ? null
                    : () => _stock(shelf, item),
              ),
            if (suggested.isNotEmpty && widget.startShopping != null)
              OutlinedButton.icon(
                icon: const Icon(Icons.playlist_add),
                label: const Text('Собрать список из недостающего'),
                onPressed: widget.busy
                    ? null
                    : () => widget.startShopping!(
                        OrderDraft(
                          recipient: own
                              ? Recipient.self
                              : Recipient.closePerson,
                          address: 'Зелёный посёлок, Садовая, 7',
                          items: suggested.map(
                            (item) => item['name'] as String,
                          ),
                        ),
                      ),
              ),
            if (editable)
              FilledButton.tonalIcon(
                onPressed: widget.busy ? null : () => _stock(shelf),
                icon: const Icon(Icons.add),
                label: const Text('Добавить запас'),
              ),
            if (own) ...[
              const SizedBox(height: 8),
              OutlinedButton(
                onPressed: widget.busy ? null : _invite,
                child: const Text('Настроить доступ'),
              ),
              for (final access in shares)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(ownerName(access['member'])),
                  subtitle: Text(_permissions[access[_category]]!),
                  trailing: TextButton(
                    onPressed: widget.busy
                        ? null
                        : () => widget.run(() async {
                            await widget.api.json(
                              'DELETE',
                              '/shelves/shares/${access['member']}?category=$_category',
                            );
                          }),
                    child: const Text('Отозвать'),
                  ),
                ),
              for (final invite in pending)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(
                    'Приглашение · ${ownerName(object(invite['access'])['member'])}',
                  ),
                  subtitle: const Text('Ждёт принятия'),
                  trailing: TextButton(
                    onPressed: widget.busy
                        ? null
                        : () => widget.run(() async {
                            await widget.api.json(
                              'DELETE',
                              '/shelves/shares/${object(invite['access'])['member']}?category=$_category',
                            );
                          }),
                    child: const Text('Отозвать'),
                  ),
                ),
            ],
          ],
        ),
      ),
    );
  }
}
