import 'package:flutter/material.dart';

abstract final class VyruchiColors {
  static const canvas = Color(0xfff6f7f1);
  static const forest = Color(0xff143a2c);
  static const green = Color(0xff17633e);
  static const lime = Color(0xffe2f2db);
  static const warm = Color(0xfffff0cf);
  static const ink = Color(0xff192c23);
  static const muted = Color(0xff4d6256);
  static const border = Color(0xffc9d3ca);
}

ThemeData vyruchiTheme() {
  final scheme = ColorScheme.fromSeed(
    seedColor: VyruchiColors.green,
    primary: VyruchiColors.green,
    surface: VyruchiColors.canvas,
    onSurface: VyruchiColors.ink,
    onSurfaceVariant: VyruchiColors.muted,
    secondaryContainer: VyruchiColors.lime,
    onSecondaryContainer: VyruchiColors.forest,
    outline: VyruchiColors.border,
  );
  final base = ThemeData(
    useMaterial3: true,
    colorScheme: scheme,
    fontFamily: 'Manrope',
    scaffoldBackgroundColor: VyruchiColors.canvas,
  );
  final shape = RoundedRectangleBorder(borderRadius: BorderRadius.circular(12));
  TextStyle? withWeight(TextStyle? style, double weight) =>
      style?.copyWith(fontVariations: [FontVariation('wght', weight)]);

  return base.copyWith(
    appBarTheme: const AppBarThemeData(
      backgroundColor: VyruchiColors.canvas,
      foregroundColor: VyruchiColors.forest,
      surfaceTintColor: Colors.transparent,
      centerTitle: false,
    ),
    inputDecorationTheme: InputDecorationThemeData(
      filled: true,
      fillColor: Colors.white,
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: const BorderSide(color: VyruchiColors.border),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size(0, 54),
        shape: shape,
        textStyle: const TextStyle(
          fontFamily: 'Manrope',
          fontSize: 16,
          fontWeight: FontWeight.w800,
          fontVariations: [FontVariation('wght', 800)],
        ),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: const Size(0, 50),
        shape: shape,
      ),
    ),
    textTheme: base.textTheme.copyWith(
      titleLarge: withWeight(base.textTheme.titleLarge, 650),
      titleMedium: withWeight(base.textTheme.titleMedium, 750),
      titleSmall: withWeight(base.textTheme.titleSmall, 650),
      labelLarge: withWeight(base.textTheme.labelLarge, 650),
      labelMedium: withWeight(base.textTheme.labelMedium, 600),
      labelSmall: withWeight(base.textTheme.labelSmall, 600),
      bodyMedium: withWeight(base.textTheme.bodyMedium, 440),
      bodySmall: withWeight(base.textTheme.bodySmall, 450),
      headlineLarge: const TextStyle(
        fontFamily: 'Manrope',
        fontSize: 34,
        height: 1.14,
        fontWeight: FontWeight.w800,
        letterSpacing: -1.25,
        color: VyruchiColors.forest,
        fontVariations: [FontVariation('wght', 800)],
      ),
      headlineSmall: const TextStyle(
        fontFamily: 'Manrope',
        fontSize: 25,
        height: 1.24,
        fontWeight: FontWeight.w800,
        letterSpacing: -.64,
        fontVariations: [FontVariation('wght', 800)],
      ),
      bodyLarge: const TextStyle(
        fontFamily: 'Manrope',
        fontSize: 16,
        height: 1.5,
        fontVariations: [FontVariation('wght', 440)],
      ),
    ),
  );
}
