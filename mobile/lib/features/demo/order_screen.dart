import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:geolocator/geolocator.dart';
import 'package:image_picker/image_picker.dart';

import '../../core/page_layout.dart';
import '../../core/theme.dart';
import 'demo_api.dart';
import 'demo_home.dart';
import 'tracking_panel.dart';

class OrderScreen extends StatefulWidget {
  const OrderScreen({
    super.key,
    required this.api,
    required this.me,
    required this.id,
  });
  final DemoApi api;
  final Json me;
  final String id;

  @override
  State<OrderScreen> createState() => _OrderScreenState();
}

class _OrderScreenState extends State<OrderScreen> {
  Timer? _poll;
  Json _order = {};
  final _checked = <int>{};
  final _selected = <int>{};
  final _evidence = <String, Future<Uint8List>>{};
  Map<String, String> _actionKeys = {};
  String? _error;
  String? _message;
  bool _busy = true;
  bool _polling = false;

  DemoApi get _api => widget.api;
  String get _path => '/orders/${widget.id}';
  String get _status => _order['status'] as String? ?? '';
  Object? get _version => _order['version'];
  Json get _delivery => object(_order['delivery']);
  bool get _isCustomer => widget.me['id'] == _order['customer_id'];
  bool get _isRecipient => widget.me['id'] == _order['recipient_id'];
  bool get _isHelper => widget.me['id'] == _order['helper_id'];
  bool get _isModerator => widget.me['role'] == 'moderator';
  List<Json> get _items => rows(_order['items']);

  @override
  void initState() {
    super.initState();
    unawaited(_refresh());
    _poll = Timer.periodic(
      const Duration(seconds: 7),
      (_) => unawaited(_tick()),
    );
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  Future<void> _tick() async {
    if (_busy ||
        _polling ||
        !mounted ||
        _order.isEmpty ||
        ModalRoute.of(context)?.isCurrent != true) {
      return;
    }
    _polling = true;
    try {
      final fresh = await _api.json('GET', _path);
      if (mounted && !_busy) _apply(fresh);
    } on DemoError {
      // Manual refresh displays the connection error without resetting the form.
    } finally {
      _polling = false;
    }
  }

  void _apply(Json order) {
    setState(() {
      if (_status != order['status']) {
        _checked.clear();
        _selected.clear();
      }
      if (_version != order['version']) {
        _evidence.clear();
        _actionKeys = {};
      }
      _order = order;
    });
  }

  Future<void> _refresh() => _run(() async {
    final order = await _api.json('GET', _path);
    if (mounted) _apply(order);
  }, initial: true);

  Future<void> _run(
    Future<void> Function() operation, {
    bool initial = false,
  }) async {
    if (_busy && !initial) return;
    setState(() {
      _busy = true;
      _error = null;
      _message = null;
    });
    try {
      await operation();
    } catch (error) {
      if (mounted) setState(() => _error = '$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _act(String name, [Json data = const {}]) => _run(() async {
    final request = '$name|$_version|$data';
    final order = await _api.json(
      'POST',
      '$_path/actions/$name',
      key: _actionKeys.putIfAbsent(request, _api.key),
      body: {'version': _version, ...data},
    );
    if (mounted) _apply(order);
  });

  Future<void> _checkout() => _run(() async {
    final result = await _api.json(
      'POST',
      '$_path/checkout',
      key: _actionKeys.putIfAbsent('checkout', _api.key),
      body: {'version': _version},
    );
    if (mounted) _apply(object(result['order']));
  });

  Future<void> _fund() => _run(() async {
    final payment = _order['payment_id'];
    final result = await _api.json(
      'POST',
      '/demo/payments/$payment/confirm',
      key: _actionKeys.putIfAbsent('fund', _api.key),
      body: {},
    );
    if (mounted) _apply(object(result['order']));
  });

  Future<void> _upload(String kind) async {
    final source = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      builder: (context) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.photo_outlined),
              title: const Text('Выбрать фото JPEG или PNG'),
              onTap: () => Navigator.pop(context, 'gallery'),
            ),
            if (!kIsWeb && defaultTargetPlatform == TargetPlatform.android)
              ListTile(
                leading: const Icon(Icons.photo_camera_outlined),
                title: const Text('Снять на камеру'),
                onTap: () => Navigator.pop(context, 'camera'),
              ),
            ListTile(
              leading: const Icon(Icons.image_search_outlined),
              title: const Text('Использовать демо-фото'),
              onTap: () => Navigator.pop(context, 'demo'),
            ),
          ],
        ),
      ),
    );
    if (source == null || !mounted) return;
    await _run(() async {
      final Uint8List bytes;
      if (source == 'demo') {
        final data = await rootBundle.load('assets/demo/$kind.jpg');
        bytes = data.buffer.asUint8List(data.offsetInBytes, data.lengthInBytes);
      } else {
        final photo = await ImagePicker().pickImage(
          source: source == 'camera' ? ImageSource.camera : ImageSource.gallery,
          maxWidth: 1600,
          maxHeight: 1600,
          imageQuality: 80,
          requestFullMetadata: false,
        );
        if (photo == null) return;
        bytes = await photo.readAsBytes();
      }
      final order = await _api.upload(widget.id, kind, _version as int, bytes);
      if (mounted) _apply(order);
    });
  }

  Future<String?> _text(
    String title,
    String label, {
    String initial = '',
    String confirm = 'Сохранить',
    bool numeric = false,
    int maxLength = 128,
  }) {
    final form = GlobalKey<FormState>();
    var value = initial;
    return showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(title),
        content: Form(
          key: form,
          child: TextFormField(
            initialValue: initial,
            maxLength: maxLength,
            decoration: InputDecoration(labelText: label),
            onChanged: (input) => value = input,
            validator: (input) =>
                input == null || input.trim().isEmpty ? 'Заполните поле' : null,
            keyboardType: numeric
                ? const TextInputType.numberWithOptions(decimal: true)
                : TextInputType.text,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('Назад'),
          ),
          FilledButton(
            onPressed: () {
              if (form.currentState!.validate()) {
                Navigator.pop(context, value.trim());
              }
            },
            child: Text(confirm),
          ),
        ],
      ),
    );
  }

  Future<void> _receipt() async {
    final amount = await _text(
      'Фактическая сумма',
      'Сумма по чеку, ₽',
      initial: switch (_order['item_budget']) {
        final int value when value >= 87000 => '870',
        _ => '',
      },
      confirm: 'Продолжить',
      numeric: true,
      maxLength: 9,
    );
    if (amount == null || !mounted) return;
    final actual = kopecks(amount);
    if (actual == null ||
        actual <= 0 ||
        actual > (_order['item_budget'] as int)) {
      setState(() => _error = 'Укажите сумму в пределах лимита покупок.');
      return;
    }
    final reference = await _text(
      'Чек из магазина',
      'Номер чека',
      initial: 'DEMO-${orderNo(_order)}',
      confirm: 'Привязать чек',
    );
    if (reference != null && mounted) {
      await _act('receipt', {'actual': actual, 'reference': reference});
    }
  }

  Future<void> _issueCode() => _run(() async {
    final result = await _api.json('POST', '$_path/code', body: {});
    if (!mounted) return;
    await showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Код получения'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            SelectableText(
              result['code'] as String,
              style: Theme.of(context).textTheme.headlineLarge,
            ),
            const SizedBox(height: 8),
            const Text(
              'Передайте код назначенному помощнику. Он действует 15 минут.',
            ),
          ],
        ),
        actions: [
          FilledButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('Готово'),
          ),
        ],
      ),
    );
  });

  Future<void> _confirmCode() async {
    final code = await _text(
      'Подтвердить вручение',
      'Код из шести цифр',
      confirm: 'Подтвердить',
      numeric: true,
      maxLength: 6,
    );
    if (code != null && mounted) await _act('confirm-delivery', {'code': code});
  }

  Future<void> _dispute() async {
    final reason = await _text(
      'Запросить ручную проверку',
      'Что нужно проверить?',
      confirm: 'Открыть спор',
      maxLength: 280,
    );
    if (reason != null && mounted) await _act('dispute', {'reason': reason});
  }

  Future<void> _sharePosition() async {
    final approved = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Показать примерное место?'),
        content: const Text(
          'Точка будет видна участникам этого поручения до двух минут. Показ можно выключить досрочно.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Назад'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Разрешить'),
          ),
        ],
      ),
    );
    if (approved != true || !mounted) return;
    await _run(() async {
      var permission = await Geolocator.checkPermission();
      if (permission == LocationPermission.denied) {
        permission = await Geolocator.requestPermission();
      }
      if (permission == LocationPermission.denied ||
          permission == LocationPermission.deniedForever) {
        throw const DemoError(
          'Разрешите геопозицию в настройках приложения или браузера.',
        );
      }
      final position = await Geolocator.getCurrentPosition(
        locationSettings: const LocationSettings(
          accuracy: LocationAccuracy.low,
          timeLimit: Duration(seconds: 8),
        ),
      );
      double coarse(double value) => (value * 300).round() / 300;
      final order = await _api.json(
        'POST',
        '$_path/actions/position',
        key: _api.key(),
        body: {
          'version': _version,
          'latitude': coarse(position.latitude),
          'longitude': coarse(position.longitude),
        },
      );
      if (mounted) {
        _apply(order);
        setState(
          () => _message = 'Примерное место видно участникам этого поручения.',
        );
      }
    });
  }

  Future<void> _replenish() => _run(() async {
    await _api.json(
      'POST',
      '$_path/replenish',
      body: {'items': _selected.toList()},
    );
    if (mounted) {
      setState(() {
        _selected.clear();
        _message = 'Выбранные продукты отмечены на семейной полке.';
      });
    }
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return PageLayout(
      appBar: AppBar(
        title: Text(
          _order.isEmpty ? 'Поручение' : 'Поручение № ${orderNo(_order)}',
        ),
        actions: [
          IconButton(
            tooltip: 'Обновить поручение',
            onPressed: _busy ? null : _refresh,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      children: [
        if (_busy) const LinearProgressIndicator(),
        if (_error case final String error) ...[
          ProblemBox(message: error),
          const SizedBox(height: 10),
        ],
        if (_message case final String message) ...[
          SectionCard(color: VyruchiColors.lime, child: Text(message)),
          const SizedBox(height: 10),
        ],
        if (_order.isNotEmpty) ...[
          Text(statusLabel(_status), style: theme.textTheme.headlineLarge),
          const SizedBox(height: 8),
          Text(
            '${_order['address']} · до ${dateTime(_order['window_end'])}',
            style: theme.textTheme.bodyMedium,
          ),
          const SizedBox(height: 16),
          if (_status == 'reviewing' || _status == 'disputed') ..._photos(),
          _shoppingList(theme),
          const SizedBox(height: 12),
          _money(theme),
          if (_status == 'delivering' || _status == 'arrived') ...[
            const SizedBox(height: 12),
            TrackingPanel(
              key: ValueKey((_status, _message)),
              api: _api,
              order: _order,
              helper: _isHelper,
            ),
          ],
          const SizedBox(height: 14),
          ..._controls(),
          if (_status != 'reviewing' && _status != 'disputed') ..._photos(),
          if (_status == 'completed' &&
              _isRecipient &&
              rows(
                _order['events'],
              ).any((ev) => ev['action'] == 'accept-review')) ...[
            const SizedBox(height: 8),
            Text(
              'Обновить запасы после приёмки',
              style: theme.textTheme.titleMedium,
            ),
            for (final (i, item) in _items.indexed)
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                value: _selected.contains(i),
                title: Text(item['name'] as String),
                onChanged: _busy
                    ? null
                    : (value) => setState(
                        () => value == true
                            ? _selected.add(i)
                            : _selected.remove(i),
                      ),
              ),
            _button(
              'Добавить выбранное на полку',
              _selected.isEmpty ? null : _replenish,
            ),
          ],
          if (_delivery['problem'] case final String reason)
            SectionCard(color: VyruchiColors.warm, child: Text(reason)),
          if (rows(_order['events']).isNotEmpty)
            ExpansionTile(
              tilePadding: EdgeInsets.zero,
              title: const Text('История поручения'),
              children: [
                for (final event in rows(_order['events']).reversed)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    title: Text(statusLabel(event['status'])),
                    subtitle: Text(dateTime(event['at'])),
                  ),
              ],
            ),
        ],
      ],
    );
  }

  Widget _shoppingList(ThemeData theme) => SectionCard(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          _isRecipient && _status == 'reviewing'
              ? 'Сверьте каждую покупку'
              : 'Список покупок',
          style: theme.textTheme.titleMedium,
        ),
        for (final (i, item) in _items.indexed)
          if ((_isRecipient && _status == 'reviewing') ||
              (_isHelper && _status == 'shopping'))
            CheckboxListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              value: _checked.contains(i),
              title: Text(item['name'] as String),
              subtitle: Text(
                item['substitutions_allowed'] == true
                    ? 'Можно заменить'
                    : 'Без замены',
              ),
              onChanged: _busy
                  ? null
                  : (value) => setState(
                      () =>
                          value == true ? _checked.add(i) : _checked.remove(i),
                    ),
            )
          else
            Padding(
              padding: const EdgeInsets.only(top: 7),
              child: Text(item['name'] as String),
            ),
      ],
    ),
  );

  Widget _money(ThemeData theme) => SectionCard(
    color: _status == 'completed' ? VyruchiColors.lime : Colors.white,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          _status == 'completed' ? 'Чек и итог' : 'Бюджет и награда',
          style: theme.textTheme.titleMedium,
        ),
        const SizedBox(height: 6),
        _amount('Лимит на покупки', _order['item_budget']),
        _amount('Награда помощнику', _order['reward']),
        _amount('Комиссия', _order['fee']),
        _amount('Демо-предоплата', _order['total']),
        if ((_delivery['actual'] as int? ?? 0) > 0)
          _amount('Фактическая сумма по чеку', _delivery['actual']),
        if (_status == 'completed')
          _amount('Начислено помощнику', _delivery['payout']),
        if (const {'completed', 'cancelled'}.contains(_status))
          _amount('Возврат заказчику', _delivery['refund']),
      ],
    ),
  );

  Widget _amount(String name, Object? value) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 3),
    child: Row(
      children: [
        Expanded(child: Text(name)),
        const SizedBox(width: 8),
        Text(rubles(value)),
      ],
    ),
  );

  List<Widget> _photos() => [
    if (_delivery['receipt_photo'] == true)
      _photo('receipt', 'Чек из магазина'),
    if (_delivery['photo'] == true)
      _photo('delivery', 'Фото доставленных покупок'),
  ];

  Widget _photo(String kind, String label) => Padding(
    padding: const EdgeInsets.only(bottom: 10),
    child: SectionCard(
      child: ExpansionTile(
        tilePadding: EdgeInsets.zero,
        leading: const Icon(Icons.photo_outlined),
        title: Text(label),
        children: [
          FutureBuilder<Uint8List>(
            future: _evidence.putIfAbsent(
              kind,
              () => _api.evidence(widget.id, kind),
            ),
            builder: (context, snapshot) {
              if (snapshot.hasData) {
                return Image.memory(
                  snapshot.data!,
                  height: 185,
                  fit: BoxFit.contain,
                  semanticLabel: label,
                );
              }
              if (snapshot.hasError) {
                return const Text('Фото недоступно. Обновите поручение.');
              }
              return const LinearProgressIndicator();
            },
          ),
        ],
      ),
    ),
  );

  Widget _button(
    String title,
    VoidCallback? action, {
    bool secondary = false,
  }) => Padding(
    padding: const EdgeInsets.only(bottom: 9),
    child: secondary
        ? OutlinedButton(onPressed: _busy ? null : action, child: Text(title))
        : FilledButton(onPressed: _busy ? null : action, child: Text(title)),
  );

  List<Widget> _controls() => [
    if (_isCustomer && _status == 'draft') _button('К демо-оплате', _checkout),
    if (_isCustomer && _status == 'awaiting_payment')
      _button('Подтвердить демо-оплату', _fund),
    if (_isCustomer &&
        const {
          'draft',
          'awaiting_payment',
          'open',
          'claimed',
        }.contains(_status))
      _button('Отменить поручение', () => _act('cancel'), secondary: true),
    if (_isHelper && _status == 'claimed')
      _button('Начать покупки', () => _act('start-shopping')),
    if (_isHelper && _status == 'shopping') ...[
      _button(
        _delivery['receipt_photo'] == true
            ? 'Заменить фото чека'
            : 'Добавить фото чека',
        () => _upload('receipt'),
        secondary: true,
      ),
      _button(
        'Указать сумму по чеку',
        _checked.length == _items.length && _delivery['receipt_photo'] == true
            ? _receipt
            : null,
      ),
    ],
    if (_isHelper && _status == 'bought')
      _button('Выехать к получателю', () => _act('start-delivery')),
    if (_isHelper && _status == 'delivering') ...[
      _button('Я на месте', () => _act('arrive')),
      if (_delivery['delayed'] != true)
        _button('Сообщить о задержке', () => _act('delay'), secondary: true),
      _button('Показать примерное место', _sharePosition, secondary: true),
      _button(
        'Выключить показ геопозиции',
        () => _act('stop-position'),
        secondary: true,
      ),
    ],
    if (_isHelper && _status == 'arrived') ...[
      _button(
        'Добавить фото покупок',
        () => _upload('delivery'),
        secondary: true,
      ),
      _button(
        'Передать на фотосверку',
        _delivery['photo'] == true ? () => _act('submit-review') : null,
      ),
    ],
    if (_isRecipient && _status == 'reviewing')
      _button(
        'Всё на месте',
        _checked.length == _items.length
            ? () => _act('accept-review', {'checks': _checked.toList()})
            : null,
      ),
    if (_isRecipient && _status == 'accepted')
      _button('Показать код получения', _issueCode),
    if (_isHelper && _status == 'accepted')
      _button('Ввести код получения', _confirmCode),
    if ((_isCustomer || _isRecipient || _isHelper) &&
        const {
          'bought',
          'delivering',
          'arrived',
          'reviewing',
          'accepted',
        }.contains(_status))
      _button('Нужна ручная проверка', _dispute, secondary: true),
    if (_isModerator && _status == 'disputed') ...[
      _button('Подтвердить расходы и награду', () => _act('resolve-accept')),
      _button(
        'Вернуть остаток и награду заказчику',
        () => _act('resolve-refund'),
        secondary: true,
      ),
    ],
  ];
}
