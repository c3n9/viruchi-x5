import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/page_layout.dart';
import 'demo_api.dart';
import 'road_map.dart';

class TrackingPanel extends StatefulWidget {
  const TrackingPanel({
    super.key,
    required this.api,
    required this.order,
    required this.helper,
  });
  final DemoApi api;
  final Json order;
  final bool helper;

  @override
  State<TrackingPanel> createState() => _TrackingPanelState();
}

class _TrackingPanelState extends State<TrackingPanel> {
  Json _tracking = {};
  Timer? _timer;
  bool _loading = false;
  bool _failed = false;

  @override
  void initState() {
    super.initState();
    unawaited(_read());
    _timer = Timer.periodic(
      const Duration(seconds: 7),
      (_) => unawaited(_read()),
    );
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _read() async {
    if (_loading || !mounted) return;
    _loading = true;
    try {
      final result = await widget.api.json(
        'GET',
        '/orders/${widget.order['id']}/tracking',
      );
      if (mounted) {
        setState(() {
          _tracking = result;
          _failed = false;
        });
      }
    } on DemoError catch (error) {
      if (mounted) {
        setState(() {
          _tracking = switch (error.status) {
            401 || 403 || 404 => {},
            _ => {'route': _tracking['route']},
          };
          _failed = true;
        });
      }
    } finally {
      _loading = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final status = _tracking['status'] ?? widget.order['status'];
    final position = object(_tracking['position']);
    final route = object(_tracking['route']);
    return SectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            widget.helper ? 'Путь к получателю' : 'Ваша доставка',
            style: theme.textTheme.titleMedium,
          ),
          const SizedBox(height: 5),
          Text('${widget.order['address']}'),
          const SizedBox(height: 10),
          if (route.isNotEmpty)
            RoadMap(
              route: route,
              sharedPosition: mapPoint([
                position['latitude'],
                position['longitude'],
              ]),
            )
          else if (!_failed)
            const LinearProgressIndicator(),
          if (_failed)
            const Text(
              'Не удалось обновить карту. Повторим попытку автоматически.',
            ),
          const SizedBox(height: 8),
          Text(statusLabel(status), style: theme.textTheme.titleSmall),
          if (_tracking['delayed'] == true ||
              object(widget.order['delivery'])['delayed'] == true)
            const Text('Помощник сообщил, что задерживается.'),
          if (position.isNotEmpty)
            Text(
              'Примерное место · ${position['latitude']}, ${position['longitude']} · ${dateTime(position['at'])}',
            )
          else if (status == 'delivering')
            const Text('Помощник пока не поделился местом.'),
        ],
      ),
    );
  }
}
