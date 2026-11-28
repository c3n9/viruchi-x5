import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:latlong2/latlong.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../core/theme.dart';
import 'demo_api.dart';

LatLng? mapPoint(Object? raw) {
  if (raw is! List || raw.length != 2 || raw[0] is! num || raw[1] is! num) {
    return null;
  }
  final lat = (raw[0] as num).toDouble();
  final lon = (raw[1] as num).toDouble();
  if (!lat.isFinite || !lon.isFinite || lat.abs() > 85 || lon.abs() > 180) {
    return null;
  }
  return LatLng(lat, lon);
}

class RoadMap extends StatefulWidget {
  const RoadMap({super.key, required this.route, this.sharedPosition});

  final Json route;
  final LatLng? sharedPosition;

  @override
  State<RoadMap> createState() => _RoadMapState();
}

class _RoadMapState extends State<RoadMap> {
  static const _tileTemplate = String.fromEnvironment(
    'VYRUCHI_TILE_TEMPLATE',
    defaultValue: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
  );
  final _controller = MapController();
  bool _ready = false;
  bool _tileError = false;
  int _tileAttempt = 0;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _zoom(int delta) {
    final camera = _controller.camera;
    _controller.move(camera.center, (camera.zoom + delta).clamp(12.0, 19.0));
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final store = mapPoint(widget.route['store']);
    final stops = <LatLng, List<int>>{};
    for (final (i, stop) in rows(widget.route['stops']).indexed) {
      final point = mapPoint(stop['point']);
      if (point != null) stops.putIfAbsent(point, () => []).add(i + 1);
    }
    if (store == null || stops.isEmpty) {
      return const Text('Маршрут появится после назначения помощника.');
    }

    final path = object(widget.route['path']);
    final geometry = path['geometry'];
    final road = geometry is List
        ? geometry.map(mapPoint).whereType<LatLng>().toList()
        : <LatLng>[];
    final frame = [store, ...stops.keys, ...road];
    final fit = CameraFit.coordinates(
      coordinates: frame,
      padding: const EdgeInsets.fromLTRB(34, 28, 48, 44),
      maxZoom: 17,
    );
    final bounds = LatLngBounds.fromPoints(frame);
    final shared = widget.sharedPosition;
    // The initial camera and the reset button always frame public demo points.
    // A shared location can appear as an overlay on the existing map.
    final visibleBounds = _ready ? _controller.camera.visibleBounds : bounds;
    final showShared = shared != null && visibleBounds.contains(shared);
    final meters = path['distance_m'];
    final seconds = path['duration_s'];

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Semantics(
          container: true,
          explicitChildNodes: true,
          label: 'Карта по дорогам OpenStreetMap',
          child: ClipRRect(
            borderRadius: BorderRadius.circular(12),
            child: SizedBox(
              height: 250,
              child: FlutterMap(
                mapController: _controller,
                options: MapOptions(
                  initialCameraFit: fit,
                  minZoom: 12,
                  maxZoom: 19,
                  backgroundColor: VyruchiColors.lime,
                  interactionOptions: const InteractionOptions(
                    flags:
                        InteractiveFlag.drag |
                        InteractiveFlag.pinchMove |
                        InteractiveFlag.pinchZoom |
                        InteractiveFlag.doubleTapZoom,
                  ),
                  onMapReady: () {
                    if (mounted) setState(() => _ready = true);
                  },
                  onPositionChanged: (_, _) {
                    if (mounted && _ready && widget.sharedPosition != null) {
                      setState(() {});
                    }
                  },
                ),
                children: [
                  TileLayer(
                    key: ValueKey(_tileAttempt),
                    urlTemplate: _tileTemplate,
                    userAgentPackageName: 'ru.vyruchi.vyruchi',
                    maxNativeZoom: 19,
                    panBuffer: 0,
                    errorTileCallback: (_, _, _) {
                      if (mounted && !_tileError) {
                        setState(() => _tileError = true);
                      }
                    },
                  ),
                  if (road.length > 1)
                    PolylineLayer(
                      polylines: [
                        Polyline(
                          points: road,
                          strokeWidth: 5,
                          color: VyruchiColors.green,
                          borderColor: Colors.white,
                          borderStrokeWidth: 2,
                        ),
                      ],
                    ),
                  MarkerLayer(
                    markers: [
                      Marker(
                        point: store,
                        width: 34,
                        height: 34,
                        child: const _Pin(
                          label: 'Магазин',
                          icon: Icons.storefront_outlined,
                        ),
                      ),
                      for (final stop in stops.entries)
                        Marker(
                          point: stop.key,
                          width: 44,
                          height: 34,
                          child: _Pin(
                            label: 'Остановка ${stop.value.join(', ')}',
                            number: stop.value.join('·'),
                          ),
                        ),
                      if (showShared)
                        Marker(
                          point: shared,
                          width: 30,
                          height: 30,
                          child: const _Pin(
                            label: 'Примерное место помощника',
                            icon: Icons.person_pin,
                          ),
                        ),
                    ],
                  ),
                  Positioned(
                    right: 6,
                    top: 6,
                    child: Column(
                      children: [
                        _control(
                          Icons.add,
                          'Приблизить карту',
                          _ready ? () => _zoom(1) : null,
                        ),
                        _control(
                          Icons.remove,
                          'Отдалить карту',
                          _ready ? () => _zoom(-1) : null,
                        ),
                        _control(
                          Icons.center_focus_strong,
                          'Показать весь маршрут',
                          _ready ? () => _controller.fitCamera(fit) : null,
                        ),
                      ],
                    ),
                  ),
                  Positioned(
                    left: 6,
                    right: 6,
                    bottom: 4,
                    child: Align(
                      alignment: Alignment.bottomRight,
                      child: TextButton(
                        style: TextButton.styleFrom(
                          backgroundColor: Colors.white,
                          foregroundColor: VyruchiColors.forest,
                          padding: const EdgeInsets.symmetric(horizontal: 6),
                          minimumSize: const Size(44, 28),
                        ),
                        onPressed: () => unawaited(
                          launchUrl(
                            Uri.parse(
                              'https://www.openstreetmap.org/copyright',
                            ),
                          ),
                        ),
                        child: const Text(
                          '© OpenStreetMap contributors',
                          textAlign: TextAlign.end,
                          style: TextStyle(fontSize: 11),
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
        const SizedBox(height: 6),
        if (meters is int && seconds is int)
          Text(
            'По дорогам · ${_distance(meters)} · около ${math.max(1, (seconds / 60).round())} мин',
            style: theme.textTheme.titleSmall,
          )
        else
          const Text('Дорожный маршрут недоступен'),
        const Text('Демо-точки на реальных улицах'),
        if (shared != null && !showShared)
          const Text('Помощник поделился местом за пределами участка карты.'),
        if (_tileError) ...[
          Text(
            'Часть карты не загрузилась. Точки и маршрут остаются на экране.',
            style: theme.textTheme.bodySmall,
          ),
          TextButton(
            onPressed: () => setState(() {
              _tileError = false;
              _tileAttempt++;
            }),
            child: const Text('Перезагрузить подложку'),
          ),
        ],
      ],
    );
  }

  String _distance(int meters) => meters < 1000
      ? '$meters м'
      : '${(meters / 1000).toStringAsFixed(1).replaceAll('.', ',')} км';

  Widget _control(IconData icon, String label, VoidCallback? pressed) =>
      Padding(
        padding: const EdgeInsets.only(bottom: 3),
        child: IconButton.filled(
          style: IconButton.styleFrom(
            backgroundColor: Colors.white,
            foregroundColor: VyruchiColors.forest,
          ),
          onPressed: pressed,
          icon: Icon(icon, size: 18),
          tooltip: label,
        ),
      );
}

class _Pin extends StatelessWidget {
  const _Pin({required this.label, this.icon, this.number});
  final String label;
  final IconData? icon;
  final String? number;

  @override
  Widget build(BuildContext context) => Semantics(
    label: label,
    child: Container(
      alignment: Alignment.center,
      padding: const EdgeInsets.symmetric(horizontal: 2),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(22),
        color: VyruchiColors.forest,
        border: Border.all(color: Colors.white, width: 2),
      ),
      child: icon == null
          ? Text(
              number!,
              style: const TextStyle(
                color: Colors.white,
                fontWeight: FontWeight.w800,
              ),
            )
          : Icon(icon, size: 17, color: Colors.white),
    ),
  );
}
