import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/page_layout.dart';
import '../../core/theme.dart';
import 'demo_api.dart';

class TrackingPanel extends StatefulWidget {
  const TrackingPanel({
    super.key,
    required this.api,
    required this.order,
    required this.helper,
    this.stop = 1,
  });
  final DemoApi api;
  final Json order;
  final bool helper;
  final int stop;

  @override
  State<TrackingPanel> createState() => _TrackingPanelState();
}

class _TrackingPanelState extends State<TrackingPanel> {
  Json _tracking = {};
  Timer? _timer;
  bool _loading = false;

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
      if (mounted) setState(() => _tracking = result);
    } on DemoError {
      if (mounted && _tracking.isNotEmpty) setState(() => _tracking = {});
    } finally {
      _loading = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final status = _tracking['status'] ?? widget.order['status'];
    final position = object(_tracking['position']);
    return SectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            widget.helper ? 'Остановка ${widget.stop}' : 'Ваша доставка',
            style: theme.textTheme.titleMedium,
          ),
          const SizedBox(height: 5),
          Text('${widget.order['address']}'),
          const SizedBox(height: 10),
          Semantics(
            image: true,
            label: 'Схема маршрута от магазина до адреса этого поручения',
            child: ClipRRect(
              borderRadius: BorderRadius.circular(12),
              child: SizedBox(
                height: 150,
                child: CustomPaint(
                  painter: _RouteMap(
                    isMoving: status == 'delivering',
                    arrived: status == 'arrived',
                  ),
                ),
              ),
            ),
          ),
          const SizedBox(height: 8),
          Text(
            'Схема · ${statusLabel(status)}',
            style: theme.textTheme.titleSmall,
          ),
          if (_tracking['delayed'] == true ||
              object(widget.order['delivery'])['delayed'] == true)
            const Text('Помощник сообщил, что задерживается.'),
          if (position.isNotEmpty)
            Text(
              'Поделился примерным местом · ${position['latitude']}, ${position['longitude']} · ${dateTime(position['at'])}',
            )
          else if (status == 'delivering')
            const Text('Помощник пока не поделился местом.'),
        ],
      ),
    );
  }
}

class _RouteMap extends CustomPainter {
  const _RouteMap({required this.isMoving, required this.arrived});
  final bool isMoving;
  final bool arrived;

  @override
  void paint(Canvas canvas, Size size) {
    final w = size.width;
    final h = size.height;
    canvas.drawRect(
      Offset.zero & size,
      Paint()..color = const Color(0xffe9efdf),
    );
    canvas.drawRRect(
      RRect.fromRectAndRadius(
        Rect.fromLTWH(w * .62, -10, w * .38, h * .43),
        const Radius.circular(24),
      ),
      Paint()..color = const Color(0xffd5e7ce),
    );
    final river = Path()
      ..moveTo(-10, h * .79)
      ..cubicTo(w * .19, h * .63, w * .43, h * .98, w + 10, h * .80);
    canvas.drawPath(
      river,
      Paint()
        ..color = const Color(0xffb7d9d9)
        ..style = PaintingStyle.stroke
        ..strokeWidth = 15,
    );
    final road = Paint()
      ..color = const Color(0xfffcfcf6)
      ..strokeWidth = 10
      ..strokeCap = StrokeCap.round;
    for (final y in [.19, .46, .65]) {
      canvas.drawLine(Offset(0, h * y), Offset(w, h * (y + .09)), road);
    }
    for (final x in [.14, .42, .68, .86]) {
      canvas.drawLine(Offset(w * x, 0), Offset(w * (x - .08), h * .72), road);
    }
    final start = Offset(w * .14, h * .58);
    final end = Offset(w * .84, h * .27);
    final middle = Offset(w * .43, h * .48);
    final route = Path()
      ..moveTo(start.dx, start.dy)
      ..lineTo(w * .38, h * .62)
      ..lineTo(middle.dx, middle.dy)
      ..lineTo(w * .67, h * .50)
      ..lineTo(w * .71, h * .28)
      ..lineTo(end.dx, end.dy);
    canvas.drawPath(
      route,
      Paint()
        ..color = VyruchiColors.green
        ..style = PaintingStyle.stroke
        ..strokeWidth = 5
        ..strokeCap = StrokeCap.round
        ..strokeJoin = StrokeJoin.round,
    );
    for (final point in [start, end]) {
      canvas.drawCircle(point, 11, Paint()..color = Colors.white);
      canvas.drawCircle(point, 7, Paint()..color = VyruchiColors.forest);
    }
    if (isMoving || arrived) {
      final point = arrived ? end : middle;
      canvas.drawCircle(point, 11, Paint()..color = VyruchiColors.forest);
      canvas.drawCircle(point, 6, Paint()..color = VyruchiColors.lime);
    }
  }

  @override
  bool shouldRepaint(_RouteMap oldDelegate) =>
      oldDelegate.isMoving != isMoving || oldDelegate.arrived != arrived;
}
