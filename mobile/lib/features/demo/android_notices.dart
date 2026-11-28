import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

abstract final class AndroidNotices {
  static const _channel = MethodChannel('ru.vyruchi.vyruchi/notices');

  static bool get available =>
      !kIsWeb && defaultTargetPlatform == TargetPlatform.android;

  static Future<bool> request() async =>
      await _channel.invokeMethod<bool>('request') ?? false;

  static Future<void> show(String id) async {
    try {
      await _channel.invokeMethod<void>('show', id);
    } on PlatformException {
      // The server inbox remains available if Android blocks notifications.
    }
  }
}
