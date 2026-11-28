import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/page_layout.dart';
import '../../../core/theme.dart';
import '../application/draft_controller.dart';
import '../domain/order_draft.dart';

class DraftScreen extends ConsumerStatefulWidget {
  const DraftScreen({super.key});

  @override
  ConsumerState<DraftScreen> createState() => _DraftScreenState();
}

class _DraftScreenState extends ConsumerState<DraftScreen> {
  final _form = GlobalKey<FormState>();
  final _addresses = {
    Recipient.self: 'Зелёный посёлок, Лесная улица, 12',
    Recipient.closePerson: 'Зелёный посёлок, Садовая улица, 7',
  };
  final _products = <String>['Молоко · 1 л', 'Хлеб · 1 шт.'];
  final _product = TextEditingController();
  late final _address = TextEditingController(text: _addresses[Recipient.self]);
  Recipient _recipient = Recipient.self;
  bool _isShoppingList = false;
  bool _saving = false;
  String? _notice;

  @override
  void dispose() {
    _address.dispose();
    _product.dispose();
    super.dispose();
  }

  void _selectRecipient(Recipient recipient) {
    if (_recipient == recipient) return;
    _addresses[_recipient] = _address.text;
    setState(() {
      _recipient = recipient;
      _address.text = _addresses[recipient]!;
    });
  }

  void _showShoppingList() {
    if (!_form.currentState!.validate()) return;
    FocusScope.of(context).unfocus();
    setState(() => _isShoppingList = true);
  }

  bool _addProduct() {
    final text = _product.text.trim();
    if (text.isEmpty ||
        _products.any((item) => item.toLowerCase() == text.toLowerCase())) {
      setState(
        () => _notice = text.isEmpty
            ? 'Введите название продукта.'
            : 'Этот продукт уже в списке.',
      );
      return false;
    }
    setState(() {
      _products.add(text);
      _product.clear();
      _notice = null;
    });
    return true;
  }

  Future<void> _save() async {
    if (_saving) return;
    if (_product.text.trim().isNotEmpty && !_addProduct()) return;
    if (_products.isEmpty) {
      setState(() => _notice = 'Добавьте хотя бы один продукт.');
      return;
    }
    setState(() {
      _saving = true;
      _notice = null;
    });
    try {
      await ref
          .read(draftProvider.notifier)
          .save(
            OrderDraft(
              recipient: _recipient,
              address: _address.text,
              items: _products,
            ),
          );
      if (mounted) context.go('/draft');
    } catch (_) {
      if (mounted) {
        setState(() {
          _saving = false;
          _notice = 'Черновик не сохранился. Попробуйте ещё раз.';
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final title = _isShoppingList ? 'Список покупок' : 'Кому и куда';
    return PageLayout(
      appBar: AppBar(
        title: Text(title),
        leading: _isShoppingList
            ? BackButton(
                onPressed: () {
                  if (_saving) return;
                  setState(() {
                    _notice = null;
                    _isShoppingList = false;
                  });
                },
              )
            : null,
      ),
      children: [
        Text(
          _isShoppingList ? 'Шаг 2 из 2' : 'Шаг 1 из 2',
          style: const TextStyle(
            color: VyruchiColors.green,
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 10),
        Text(
          _isShoppingList ? 'Что купить?' : 'Кого выручим?',
          style: Theme.of(context).textTheme.headlineLarge,
        ),
        const SizedBox(height: 16),
        if (_isShoppingList) ..._shoppingList() else _recipientForm(),
      ],
    );
  }

  Widget _recipientForm() {
    return Form(
      key: _form,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const Text('Оформите заявку для себя или согласованного получателя.'),
          const SizedBox(height: 16),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              ChoiceChip(
                label: const Text('Для себя'),
                selected: _recipient == Recipient.self,
                onSelected: (_) => _selectRecipient(Recipient.self),
              ),
              ChoiceChip(
                label: const Text('Для близкого'),
                selected: _recipient == Recipient.closePerson,
                onSelected: (_) => _selectRecipient(Recipient.closePerson),
              ),
            ],
          ),
          const SizedBox(height: 16),
          SectionCard(
            color: VyruchiColors.lime,
            child: Text(
              _recipient == Recipient.self
                  ? 'Получатель — вы'
                  : 'Валентина · демо\nСогласованный получатель',
              style: const TextStyle(fontWeight: FontWeight.w700),
            ),
          ),
          const SizedBox(height: 18),
          TextFormField(
            key: const ValueKey('delivery-address'),
            controller: _address,
            maxLength: 140,
            decoration: const InputDecoration(
              labelText: 'Адрес получателя',
              counterText: '',
            ),
            validator: (value) =>
                value == null || value.trim().isEmpty ? 'Укажите адрес.' : null,
          ),
          const SizedBox(height: 8),
          const Text('Для проверки используйте вымышленный адрес.'),
          const SizedBox(height: 22),
          FilledButton(
            onPressed: _showShoppingList,
            child: const Text('Далее: список покупок'),
          ),
        ],
      ),
    );
  }

  List<Widget> _shoppingList() {
    return [
      const Text(
        'Добавьте продукты. Количество можно указать в названии строки.',
      ),
      const SizedBox(height: 12),
      if (_products.isNotEmpty)
        SectionCard(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 3),
          child: Column(
            children: [
              for (final product in _products)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(product),
                  trailing: IconButton(
                    tooltip: 'Убрать $product',
                    onPressed: _saving
                        ? null
                        : () => setState(() {
                            _products.remove(product);
                            _notice = null;
                          }),
                    icon: const Icon(Icons.close),
                  ),
                ),
            ],
          ),
        ),
      const SizedBox(height: 16),
      TextField(
        key: const ValueKey('new-product'),
        controller: _product,
        enabled: !_saving,
        maxLength: 100,
        onSubmitted: (_) => _addProduct(),
        textInputAction: TextInputAction.done,
        decoration: const InputDecoration(
          labelText: 'Новый продукт',
          hintText: 'Например, яблоки · 1 кг',
          counterText: '',
        ),
      ),
      if (_notice case final notice?) ...[
        const SizedBox(height: 8),
        Semantics(
          liveRegion: true,
          child: Text(
            notice,
            style: TextStyle(color: Theme.of(context).colorScheme.error),
          ),
        ),
      ],
      const SizedBox(height: 10),
      OutlinedButton(
        onPressed: _saving ? null : _addProduct,
        child: const Text('Добавить продукт'),
      ),
      const SizedBox(height: 16),
      FilledButton(
        onPressed: _saving ? null : _save,
        child: Text(_saving ? 'Сохраняем…' : 'Сохранить черновик'),
      ),
    ];
  }
}
