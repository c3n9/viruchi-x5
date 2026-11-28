import 'package:flutter/material.dart';

import '../../core/page_layout.dart';
import '../../core/theme.dart';
import '../orders/domain/order_draft.dart';
import 'demo_api.dart';
import 'demo_home.dart';

class OrderEditor extends StatefulWidget {
  const OrderEditor({
    super.key,
    required this.api,
    required this.me,
    this.draft,
  });
  final DemoApi api;
  final Json me;
  final OrderDraft? draft;

  @override
  State<OrderEditor> createState() => _OrderEditorState();
}

class _OrderEditorState extends State<OrderEditor> {
  final _form = GlobalKey<FormState>();
  final _budget = TextEditingController(text: '1000');
  final _reward = TextEditingController(text: '150');
  late final TextEditingController _address;
  late final TextEditingController _products;
  late String _recipient;
  late String _createKey;
  Json? _requestBody;
  int _hours = 2;
  int _weight = 500;
  bool _substitutions = false;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _createKey = widget.api.key();
    final draft = widget.draft;
    _address = TextEditingController(
      text: draft?.address ?? 'Зелёный посёлок, Садовая, 7',
    );
    _products = TextEditingController(text: draft?.items.join('\n') ?? '');
    _recipient = draft?.recipient == Recipient.closePerson
        ? widget.me['recipient_id'] as String
        : widget.me['id'] as String;
  }

  @override
  void dispose() {
    _address.dispose();
    _products.dispose();
    _budget.dispose();
    _reward.dispose();
    super.dispose();
  }

  List<String> _lines(String text) => text
      .split('\n')
      .map((line) => line.trim())
      .where((line) => line.isNotEmpty)
      .toList();

  Future<void> _save() async {
    if (_busy || !_form.currentState!.validate()) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    final now = DateTime.now().toUtc();
    _requestBody ??= {
      'recipient_id': _recipient,
      'address_id': widget.me['address_id'],
      'store_id': widget.me['store_id'],
      'address': _address.text.trim(),
      'items': [
        for (final name in _lines(_products.text))
          {
            'name': name,
            'quantity': 1,
            'unit': 'поз.',
            'expected_max_price': 0,
            'substitutions_allowed': _substitutions,
          },
      ],
      'item_budget': kopecks(_budget.text),
      'reward': kopecks(_reward.text),
      'weight_grams': _weight,
      'window_start': now.toIso8601String(),
      'window_end': now.add(Duration(hours: _hours)).toIso8601String(),
    };
    try {
      final order = await widget.api.json(
        'POST',
        '/orders',
        body: _requestBody,
        key: _createKey,
      );
      if (mounted) Navigator.pop(context, order);
    } on DemoError catch (error) {
      if (error.status != null && error.status! < 500) {
        _requestBody = null;
        _createKey = widget.api.key();
      }
      if (mounted) setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final locked = _busy || _requestBody != null;
    return Form(
      key: _form,
      child: PageLayout(
        appBar: AppBar(title: const Text('Новое поручение')),
        children: [
          Text('Попросить о покупке', style: theme.textTheme.headlineLarge),
          const SizedBox(height: 10),
          const Text('Пятёрочка · Зелёный посёлок'),
          const SizedBox(height: 20),
          DropdownButtonFormField<String>(
            initialValue: _recipient,
            decoration: const InputDecoration(labelText: 'Для кого покупки'),
            items: [
              DropdownMenuItem(
                value: widget.me['id'] as String,
                child: const Text('Для себя'),
              ),
              DropdownMenuItem(
                value: widget.me['recipient_id'] as String,
                child: const Text('Для близкого · Лидия'),
              ),
            ],
            onChanged: locked
                ? null
                : (value) => setState(() => _recipient = value!),
          ),
          const SizedBox(height: 12),
          TextFormField(
            controller: _address,
            readOnly: locked,
            maxLength: 160,
            decoration: const InputDecoration(
              labelText: 'Адрес доставки',
              prefixIcon: Icon(Icons.location_on_outlined),
            ),
            validator: (value) =>
                value == null || value.trim().isEmpty ? 'Укажите адрес' : null,
          ),
          const SizedBox(height: 8),
          TextFormField(
            controller: _products,
            readOnly: locked,
            minLines: 3,
            maxLines: 8,
            decoration: const InputDecoration(
              labelText: 'Список покупок',
              hintText: 'Молоко 1 л\nХлеб цельнозерновой',
              alignLabelWithHint: true,
              helperText: 'Одна покупка на строку. Можно указать количество.',
              helperMaxLines: 2,
            ),
            validator: (value) {
              final lines = _lines(value ?? '');
              return lines.isEmpty ||
                      lines.length > 30 ||
                      lines.any((line) => line.characters.length > 100)
                  ? 'Добавьте от 1 до 30 покупок до 100 знаков каждая'
                  : null;
            },
          ),
          SwitchListTile.adaptive(
            contentPadding: EdgeInsets.zero,
            value: _substitutions,
            onChanged: locked
                ? null
                : (value) => setState(() => _substitutions = value),
            title: const Text('Можно выбрать замену'),
          ),
          const SizedBox(height: 6),
          Row(
            children: [
              Expanded(
                child: DropdownButtonFormField<int>(
                  initialValue: _hours,
                  decoration: const InputDecoration(labelText: 'Окно доставки'),
                  items: const [
                    DropdownMenuItem(value: 1, child: Text('1 час')),
                    DropdownMenuItem(value: 2, child: Text('2 часа')),
                    DropdownMenuItem(value: 4, child: Text('4 часа')),
                  ],
                  onChanged: locked
                      ? null
                      : (value) => setState(() => _hours = value!),
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: DropdownButtonFormField<int>(
                  initialValue: _weight,
                  decoration: const InputDecoration(labelText: 'Вес до'),
                  items: const [
                    DropdownMenuItem(value: 500, child: Text('0,5 кг')),
                    DropdownMenuItem(value: 1000, child: Text('1 кг')),
                    DropdownMenuItem(value: 2000, child: Text('2 кг')),
                  ],
                  onChanged: locked
                      ? null
                      : (value) => setState(() => _weight = value!),
                ),
              ),
            ],
          ),
          const SizedBox(height: 20),
          Text('Бюджет и награда', style: theme.textTheme.headlineSmall),
          const SizedBox(height: 6),
          const Text(
            'Помощник покупает в пределах лимита. Остаток вернётся после расчёта.',
          ),
          const SizedBox(height: 12),
          TextFormField(
            controller: _budget,
            readOnly: locked,
            decoration: const InputDecoration(
              labelText: 'Максимум на продукты',
              suffixText: '₽',
            ),
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            onChanged: (_) => setState(() {}),
            validator: (value) {
              final amount = kopecks(value ?? '');
              return amount == null || amount <= 0 || amount > 150000
                  ? 'Укажите сумму до 1 500 ₽'
                  : null;
            },
          ),
          const SizedBox(height: 12),
          TextFormField(
            controller: _reward,
            readOnly: locked,
            decoration: const InputDecoration(
              labelText: 'Награда помощнику',
              suffixText: '₽',
            ),
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            onChanged: (_) => setState(() {}),
            validator: (value) =>
                kopecks(value ?? '') == null ? 'Укажите сумму или 0' : null,
          ),
          const SizedBox(height: 12),
          SectionCard(
            color: VyruchiColors.lime,
            child: ListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('Демо-предоплата'),
              trailing: Text(
                rubles(
                  (kopecks(_budget.text) ?? 0) + (kopecks(_reward.text) ?? 0),
                ),
                style: theme.textTheme.titleMedium,
              ),
            ),
          ),
          const SizedBox(height: 16),
          if (_error case final String error) ...[
            ProblemBox(message: error),
            const SizedBox(height: 12),
          ],
          FilledButton(
            onPressed: _busy ? null : _save,
            child: Text(_busy ? 'Сохраняем…' : 'Проверить поручение'),
          ),
        ],
      ),
    );
  }
}
