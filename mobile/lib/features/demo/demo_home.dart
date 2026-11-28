import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/page_layout.dart';
import '../../core/theme.dart';
import '../orders/domain/order_draft.dart';
import 'android_notices.dart';
import 'demo_api.dart';
import 'order_editor.dart';
import 'order_screen.dart';
import 'road_map.dart';
import 'shelf_screen.dart';
import 'tracking_panel.dart';

class DemoHome extends StatefulWidget {
  const DemoHome({super.key, this.draft, this.inboxRequest, this.api});

  final OrderDraft? draft;
  final String? inboxRequest;
  final DemoApi? api;

  @override
  State<DemoHome> createState() => _DemoHomeState();
}

class _DemoHomeState extends State<DemoHome> {
  late final api = widget.api ?? DemoApi();
  Timer? _poll;
  Json _me = {};
  List<Json> _orders = [];
  List<Json> _nearby = [];
  List<Json> _notices = [];
  Json _shelf = {};
  Json _helperRoute = {};
  String _profile = 'customer';
  String? _failure;
  int _tab = 0;
  bool _busy = true;
  bool _polling = false;
  bool _draftOpened = false;
  bool _androidNotices = false;
  bool _fcmConfigured = false;
  String? _installation;
  String? _pushProfile;
  DateTime _nextPushRefresh = DateTime.fromMillisecondsSinceEpoch(0);

  String get _role => _me['role'] as String? ?? '';
  bool get _helper => _role == 'helper';
  bool get _family => _role == 'recipient' || _role == 'customer';
  int get _unread => _notices.where((notice) => notice['read'] != true).length;

  @override
  void initState() {
    super.initState();
    unawaited(_start());
    _poll = Timer.periodic(
      const Duration(seconds: 7),
      (_) => unawaited(_tick()),
    );
  }

  @override
  void didUpdateWidget(covariant DemoHome oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.inboxRequest != null &&
        widget.inboxRequest != oldWidget.inboxRequest) {
      _tab = 3;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        final dashboard = ModalRoute.of(context);
        if (dashboard != null && !dashboard.isCurrent) {
          Navigator.of(context).popUntil((route) => route == dashboard);
        }
      });
    }
  }

  @override
  void dispose() {
    _poll?.cancel();
    api.close();
    super.dispose();
  }

  Future<void> _start() async {
    if (AndroidNotices.available) {
      final settings = await AndroidNotices.settings();
      if (!mounted) return;
      _installation = settings['installation'] as String?;
      _pushProfile = settings['profile'] as String?;
      _fcmConfigured = settings['configured'] == true;
      _androidNotices = _pushProfile != null && settings['allowed'] == true;
    }
    await _connect(
      _pushProfile ?? _profile,
      openInbox: widget.inboxRequest != null,
    );
  }

  Future<void> _connect(String profile, {bool openInbox = false}) async {
    setState(() {
      _busy = true;
      _failure = null;
    });
    try {
      final useNotices = _androidNotices;
      if (_pushProfile != null && _pushProfile != profile) {
        if (_fcmConfigured) await api.signIn(_pushProfile!);
        await _setAndroidNotices(false);
      }
      if (!mounted) return;
      setState(() {
        _profile = profile;
        _tab = openInbox ? 3 : 0;
        _me = {};
        _orders = [];
        _nearby = [];
        _notices = [];
        _shelf = {};
        _helperRoute = {};
      });
      final result = await api.signIn(profile);
      if (!mounted) return;
      setState(() => _me = result);
      await _pull(announce: false);
      if (AndroidNotices.available && (useNotices || _pushProfile != null)) {
        await _setAndroidNotices(useNotices);
      }
    } catch (failure) {
      _showFailure(failure);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
    if (mounted && !_draftOpened && widget.draft != null && _failure == null) {
      _draftOpened = true;
      unawaited(_create(widget.draft));
    }
  }

  Future<void> _setAndroidNotices(bool enabled) async {
    final path = '/notices/devices/$_installation';
    if (_fcmConfigured && _installation != null) {
      if (enabled) {
        final token = await AndroidNotices.token();
        if (token == null) {
          throw const DemoError('Android запретил уведомления.');
        }
        await api.json('PUT', path, body: {'token': token});
        _nextPushRefresh = DateTime.now().add(const Duration(minutes: 5));
      } else {
        await api.json('DELETE', path);
      }
    }
    _pushProfile = enabled ? _profile : null;
    await AndroidNotices.setProfile(_pushProfile);
    if (mounted) setState(() => _androidNotices = enabled);
  }

  Future<void> _refreshPush() async {
    if (!_fcmConfigured ||
        !_androidNotices ||
        DateTime.now().isBefore(_nextPushRefresh)) {
      return;
    }
    final settings = await AndroidNotices.settings();
    await _setAndroidNotices(settings['allowed'] == true);
  }

  Future<void> _pull({bool announce = true}) async {
    final profile = _profile;
    final result = await Future.wait([
      api.json('GET', '/orders'),
      api.json('GET', '/notices'),
      if (_helper)
        api.json('GET', '/orders/nearby')
      else
        Future.value(<String, dynamic>{}),
      if (_family)
        api.json('GET', '/shelves')
      else
        Future.value(<String, dynamic>{}),
      if (_helper)
        api.json('GET', '/routes/active')
      else
        Future.value(<String, dynamic>{}),
    ]);
    if (!mounted || profile != _profile) return;
    final notices = rows(result[1]['items']);
    if (announce && _androidNotices && !_fcmConfigured) {
      final known = _notices.map((notice) => notice['id']).toSet();
      for (final notice in notices.where(
        (n) => n['read'] != true && !known.contains(n['id']),
      )) {
        unawaited(AndroidNotices.show(notice['id'] as String));
      }
    }
    setState(() {
      _orders = rows(result[0]['items']);
      _notices = notices;
      _nearby = rows(result[2]['items']);
      _shelf = result[3];
      _helperRoute = result[4];
      _failure = null;
    });
  }

  Future<void> _run(Future<void> Function() operation) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      await operation();
      await _pull();
    } catch (failure) {
      _showFailure(failure);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _showFailure(Object failure) {
    if (!mounted) return;
    setState(() {
      _failure = '$failure';
      if (failure is DemoError && failure.status == 401) {
        _me = {};
        _orders = [];
        _nearby = [];
        _notices = [];
        _shelf = {};
        _helperRoute = {};
      }
    });
  }

  Future<void> _tick() async {
    if (_busy ||
        _polling ||
        _me.isEmpty ||
        !mounted ||
        ModalRoute.of(context)?.isCurrent != true) {
      return;
    }
    _polling = true;
    try {
      await _pull();
      if (!_busy &&
          mounted &&
          _fcmConfigured &&
          _androidNotices &&
          !DateTime.now().isBefore(_nextPushRefresh)) {
        await _run(_refreshPush);
      }
    } on DemoError catch (failure) {
      if (failure.status == 401) _showFailure(failure);
    } finally {
      _polling = false;
    }
  }

  Future<void> _create([OrderDraft? draft]) async {
    final saved = await Navigator.of(context).push<Json>(
      MaterialPageRoute(
        builder: (_) => OrderEditor(api: api, me: _me, draft: draft),
      ),
    );
    if (!mounted) return;
    if (saved != null) {
      await _open(saved['id'] as String, reload: false);
    }
    await _run(() async {});
  }

  Future<void> _open(String id, {bool reload = true}) async {
    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => OrderScreen(api: api, me: _me, id: id),
      ),
    );
    if (mounted && reload) await _run(() async {});
  }

  Future<void> _claim(Json order) async {
    final approved = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Принять поручение?'),
        content: Text(
          'Вы сможете оплатить в магазине до ${rubles(order['item_budget'])}. '
          'После приёмки вам вернут сумму по чеку и начислят ${rubles(order['reward'])} награды. В демо расчёт условный.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Назад'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Согласен на аванс'),
          ),
        ],
      ),
    );
    if (approved != true || !mounted) return;
    final id = order['id'] as String;
    var claimed = false;
    await _run(() async {
      await api.json(
        'POST',
        '/orders/$id/claim',
        key: api.key(),
        body: {'version': order['version'], 'advance_consent': true},
      );
      claimed = true;
    });
    if (claimed && mounted) await _open(id);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Image.asset(
          'assets/brand/wordmark.png',
          height: 31,
          semanticLabel: 'Выручи',
        ),
        actions: [
          IconButton(
            tooltip: 'Обновить',
            onPressed: _busy
                ? null
                : () => _me.isEmpty ? _connect(_profile) : _run(() async {}),
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: SafeArea(
        top: false,
        child: SingleChildScrollView(
          key: ValueKey(_tab),
          padding: const EdgeInsets.fromLTRB(20, 12, 20, 28),
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 480),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  DropdownButtonFormField<String>(
                    key: ValueKey(_profile),
                    initialValue: _profile,
                    decoration: const InputDecoration(
                      labelText: 'Демо-профиль',
                      prefixIcon: Icon(Icons.person_outline),
                    ),
                    items: [
                      for (final entry in profiles.entries)
                        DropdownMenuItem(
                          value: entry.key,
                          child: Text(entry.value),
                        ),
                    ],
                    onChanged: _busy
                        ? null
                        : (value) {
                            if (value != null &&
                                (value != _profile || _me.isEmpty)) {
                              unawaited(_connect(value));
                            }
                          },
                  ),
                  const SizedBox(height: 16),
                  if (_busy) const LinearProgressIndicator(),
                  if (_failure case final String failure) ...[
                    ProblemBox(message: failure),
                    const SizedBox(height: 12),
                  ],
                  if (_me.isNotEmpty)
                    ...switch (_tab) {
                      1 => _route(theme),
                      2 => [
                        ShelfScreen(
                          api: api,
                          data: _shelf,
                          run: _run,
                          busy: _busy,
                          me: _me,
                          startShopping: _role == 'customer' ? _create : null,
                        ),
                      ],
                      3 => _inbox(theme),
                      _ => _orderList(theme),
                    },
                ],
              ),
            ),
          ),
        ),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (index) => setState(() => _tab = index),
        destinations: [
          const NavigationDestination(
            icon: Icon(Icons.receipt_long_outlined),
            label: 'Заказы',
          ),
          const NavigationDestination(
            icon: Icon(Icons.route_outlined),
            label: 'Маршрут',
          ),
          const NavigationDestination(
            icon: Icon(Icons.inventory_2_outlined),
            label: 'Запасы',
          ),
          NavigationDestination(
            icon: Badge(
              isLabelVisible: _unread > 0,
              label: Text('$_unread'),
              child: const Icon(Icons.notifications_none),
            ),
            label: 'Уведомления',
          ),
        ],
      ),
    );
  }

  List<Widget> _orderList(ThemeData theme) => [
    Text(
      _role == 'moderator'
          ? 'Ручная проверка'
          : _helper
          ? 'Поручения рядом'
          : 'Ваши поручения',
      style: theme.textTheme.headlineLarge,
    ),
    const SizedBox(height: 10),
    if (_role == 'customer') ...[
      const Text('Зелёный посёлок · покупки для себя или близкого'),
      const SizedBox(height: 14),
      FilledButton.icon(
        onPressed: _busy ? null : _create,
        icon: const Icon(Icons.add),
        label: const Text('Новое поручение'),
      ),
    ],
    if (_helper) ...[
      const Text(
        'Пятёрочка · Зелёный посёлок. Можно взять до 3 совместимых поручений общим весом до 4 кг.',
      ),
      const SizedBox(height: 12),
      if (_nearby.isEmpty)
        const SectionCard(child: Text('Пока рядом нет оплаченных поручений.')),
      for (final order in _nearby) _card(theme, order, nearby: true),
      const SizedBox(height: 18),
      Text('Мои поручения', style: theme.textTheme.headlineSmall),
    ],
    if (_orders.isEmpty) ...[
      const SizedBox(height: 12),
      SectionCard(
        child: Text(
          _role == 'moderator'
              ? 'Открытых споров пока нет.'
              : 'Здесь появятся ваши поручения и их статусы.',
        ),
      ),
    ],
    for (final order in _orders) _card(theme, order),
  ];

  Widget _card(ThemeData theme, Json order, {bool nearby = false}) {
    final items = rows(order['items']);
    return Padding(
      padding: const EdgeInsets.only(top: 12),
      child: SectionCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              nearby ? 'Пятёрочка · рядом' : 'Поручение № ${orderNo(order)}',
              style: theme.textTheme.titleMedium,
            ),
            const SizedBox(height: 4),
            Text(
              items.map((item) => item['name']).join(' · '),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
            ),
            const SizedBox(height: 5),
            Text(
              nearby
                  ? 'До ${rubles(order['item_budget'])} на покупки · ${rubles(order['reward'])} награда'
                  : statusLabel(order['status']),
              style: theme.textTheme.bodyMedium?.copyWith(
                color: VyruchiColors.green,
              ),
            ),
            const SizedBox(height: 10),
            OutlinedButton(
              onPressed: _busy
                  ? null
                  : () => nearby ? _claim(order) : _open(order['id'] as String),
              child: Text(nearby ? 'Принять поручение' : 'Открыть поручение'),
            ),
          ],
        ),
      ),
    );
  }

  List<Widget> _route(ThemeData theme) {
    final stops = rows(_helperRoute['stops']);
    final stopNumbers = {
      for (final (i, stop) in stops.indexed) stop['order_id']: i + 1,
    };
    final active = _orders
        .where(
          (order) =>
              order['helper_id'] != null &&
              !const {
                'completed',
                'cancelled',
                'disputed',
              }.contains(order['status']),
        )
        .toList();
    return [
      Text(
        _helper ? 'Мой маршрут' : 'Где покупки',
        style: theme.textTheme.headlineLarge,
      ),
      const SizedBox(height: 12),
      if (active.isEmpty)
        const SectionCard(
          child: Text('Маршрут появится, когда помощник примет поручение.'),
        ),
      if (_helper && active.isNotEmpty) ...[
        SectionCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'Пятёрочка · Зелёный посёлок',
                style: theme.textTheme.titleMedium,
              ),
              const SizedBox(height: 10),
              if (stops.isNotEmpty)
                RoadMap(
                  key: ValueKey(
                    stops.map((stop) => stop['order_id']).join(','),
                  ),
                  route: _helperRoute,
                )
              else
                const Text(
                  'Остановки пройдены. Завершите получение в карточке поручения.',
                ),
            ],
          ),
        ),
        const SizedBox(height: 10),
      ],
      for (final order in active) ...[
        if (_helper)
          SectionCard(
            child: ListTile(
              contentPadding: EdgeInsets.zero,
              leading: CircleAvatar(
                child: switch (stopNumbers[order['id']]) {
                  final int number => Text('$number'),
                  null => const Icon(Icons.check),
                },
              ),
              title: Text(order['address'] as String),
              subtitle: Text(statusLabel(order['status'])),
            ),
          )
        else
          TrackingPanel(
            key: ValueKey(order['id']),
            api: api,
            order: order,
            helper: false,
          ),
        const SizedBox(height: 8),
        OutlinedButton(
          onPressed: () => _open(order['id'] as String),
          child: Text('Открыть № ${orderNo(order)}'),
        ),
        const SizedBox(height: 14),
      ],
    ];
  }

  List<Widget> _inbox(ThemeData theme) => [
    Text('Уведомления', style: theme.textTheme.headlineLarge),
    const SizedBox(height: 12),
    if (AndroidNotices.available)
      SwitchListTile.adaptive(
        contentPadding: EdgeInsets.zero,
        title: const Text('Уведомления Android'),
        subtitle: Text(
          _fcmConfigured
              ? 'Показывать новые события, даже когда приложение свёрнуто'
              : 'Показывать события в открытом приложении. Для фоновых нужен Firebase.',
        ),

        value: _androidNotices,
        onChanged: _busy
            ? null
            : (value) => _run(() async {
                if (value && !await AndroidNotices.request()) return;
                await _setAndroidNotices(value);
              }),
      ),
    if (_unread > 0)
      OutlinedButton(
        onPressed: _busy
            ? null
            : () => _run(() async {
                await api.json('POST', '/notices/read', body: {});
              }),
        child: const Text('Отметить прочитанными'),
      ),
    if (_notices.isEmpty)
      const SectionCard(child: Text('Новые события появятся здесь.')),
    for (final notice in _notices)
      ListTile(
        contentPadding: EdgeInsets.zero,
        leading: Icon(
          notice['read'] == true ? Icons.notifications_none : Icons.circle,
          size: 18,
        ),
        title: Text(notice['title'] as String),
        subtitle: Text(dateTime(notice['at'])),
        trailing: const Icon(Icons.chevron_right),
        onTap: () {
          if (notice['order_id'] case final String id) {
            unawaited(_open(id));
          } else {
            setState(() => _tab = 2);
          }
        },
      ),
  ];
}

class ProblemBox extends StatelessWidget {
  const ProblemBox({super.key, required this.message});
  final String message;

  @override
  Widget build(BuildContext context) => SectionCard(
    color: Theme.of(context).colorScheme.errorContainer,
    child: Semantics(liveRegion: true, child: Text(message)),
  );
}
