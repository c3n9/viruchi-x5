import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;

typedef Json = Map<String, dynamic>;

List<Json> rows(Object? value) => switch (value) {
  List<dynamic> list => list.cast<Json>(),
  _ => const [],
};

Json object(Object? value) => value is Json ? value : const {};

class DemoError implements Exception {
  const DemoError(this.message, {this.status});

  final String message;
  final int? status;

  @override
  String toString() => message;
}

class DemoApi {
  DemoApi({http.Client? client}) : _client = client ?? http.Client();

  final http.Client _client;
  final Random _random = Random.secure();
  String _token = '';

  static Uri get base {
    const override = String.fromEnvironment('VYRUCHI_API');
    if (override.isNotEmpty) return Uri.parse(override);
    if (kIsWeb) return Uri.base;
    return Uri.parse('http://127.0.0.1:8080');
  }

  String key() => List.generate(
    16,
    (_) => _random.nextInt(256).toRadixString(16).padLeft(2, '0'),
  ).join();

  Future<Json> signIn(String profile) async {
    _token = '';
    final session = await json(
      'POST',
      '/auth/demo-login',
      body: {'profile': profile},
    );
    final token = session['access_token'];
    if (token is! String || token.isEmpty) {
      throw const DemoError('Сервер не вернул токен сессии.');
    }
    _token = token;
    return json('GET', '/me');
  }

  Future<Json> json(
    String method,
    String path, {
    Json? body,
    String? key,
  }) async {
    final response = await _send(
      method,
      path,
      body: body == null ? null : utf8.encode(jsonEncode(body)),
      media: body == null ? null : 'application/json',
      key: key,
    );
    if (response.bodyBytes.isEmpty) return {};
    return _decode(response);
  }

  Future<Json> upload(
    String id,
    String type,
    int version,
    Uint8List image,
  ) async {
    final response = await _send(
      'PUT',
      '/orders/$id/evidence/$type',
      body: image,
      media: 'application/octet-stream',
      key: key(),
      version: version,
    );
    return _decode(response);
  }

  Future<Uint8List> evidence(String id, String type) async =>
      (await _send('GET', '/orders/$id/evidence/$type')).bodyBytes;

  Future<http.Response> _send(
    String method,
    String path, {
    List<int>? body,
    String? media,
    String? key,
    int? version,
  }) async {
    final request = http.Request(method, base.resolve('/api/v1$path'));
    if (_token.isNotEmpty) request.headers['Authorization'] = 'Bearer $_token';
    if (media != null) request.headers['Content-Type'] = media;
    if (key != null) request.headers['Idempotency-Key'] = key;
    if (version != null) request.headers['X-Order-Version'] = '$version';
    if (body != null) request.bodyBytes = body;

    final http.Response response;
    try {
      response = await _client
          .send(request)
          .then(http.Response.fromStream)
          .timeout(const Duration(seconds: 12));
    } on TimeoutException {
      throw const DemoError('Сервер отвечает дольше обычного. Обновите экран.');
    } on http.ClientException {
      throw const DemoError(
        'Нет связи с сервером «Выручи». Проверьте запуск API.',
      );
    }
    if (response.statusCode >= 200 && response.statusCode < 300) {
      return response;
    }
    String message = 'Ошибка сервера (${response.statusCode})';
    if (response.statusCode == 401) {
      message = 'Сессия завершилась. Обновите экран для повторного входа.';
    } else if (response.headers['content-type']?.contains('json') == true) {
      final title = _decode(response)['title'];
      if (title is String) message = title;
    }
    throw DemoError(message, status: response.statusCode);
  }

  Json _decode(http.Response response) {
    try {
      return jsonDecode(utf8.decode(response.bodyBytes)) as Json;
    } on FormatException {
      throw const DemoError('Проверьте адрес API «Выручи».');
    } on TypeError {
      throw const DemoError('Сервер вернул неожиданный ответ.');
    }
  }

  void close() => _client.close();
}

const customerId = '00000000-0000-4000-8000-000000000001';
const recipientId = '00000000-0000-4000-8000-000000000002';

const profiles = {
  'customer': 'Анна · заказчик',
  'recipient': 'Лидия · получатель',
  'helper': 'Михаил · помощник',
  'helper-2': 'Олег · помощник',
  'moderator': 'Модератор',
};

const statuses = {
  'draft': 'Черновик',
  'awaiting_payment': 'Ждёт предоплату',
  'open': 'Ищем помощника',
  'claimed': 'Помощник назначен',
  'shopping': 'Собираем покупки',
  'bought': 'Покупки собраны',
  'delivering': 'Покупки в пути',
  'arrived': 'Помощник прибыл',
  'reviewing': 'Открыта фотосверка',
  'accepted': 'Список сверен',
  'completed': 'Расчёт завершён',
  'disputed': 'На ручной проверке',
  'cancelled': 'Поручение закрыто',
};

const stockStates = {
  'unknown': 'Неизвестно',
  'in_stock': 'Есть',
  'running_low': 'Заканчивается',
  'out_of_stock': 'Закончилось',
};

String ownerName(Object? id) => id == customerId ? 'Анна' : 'Лидия';
String orderNo(Json order) =>
    (order['id'] as String).substring(0, 6).toUpperCase();
String statusLabel(Object? status) => statuses[status] ?? 'Ожидает обновления';

String rubles(Object? amount) {
  final value = amount is int ? amount : 0;
  final whole = value ~/ 100;
  final cents = (value % 100).toString().padLeft(2, '0');
  return value % 100 == 0 ? '$whole ₽' : '$whole,$cents ₽';
}

int? kopecks(String text) {
  final match = RegExp(
    r'^(\d{1,6})(?:[,.](\d{1,2}))?$',
  ).firstMatch(text.trim());
  if (match == null) return null;
  return int.parse(match[1]!) * 100 +
      int.parse((match[2] ?? '').padRight(2, '0'));
}

String dateTime(Object? input) {
  final date = input is String ? DateTime.tryParse(input)?.toLocal() : null;
  if (date == null) return '—';
  String two(int n) => n.toString().padLeft(2, '0');
  return '${two(date.day)}.${two(date.month)} · ${two(date.hour)}:${two(date.minute)}';
}
