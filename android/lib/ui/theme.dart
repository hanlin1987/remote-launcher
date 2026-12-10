import 'package:flutter/material.dart';

/// 参考 Extendo 的深色桌面风：深蓝底、分层卡片、蓝色强调、克制的灰字。
class AppColors {
  static const bg = Color(0xFF0E131B);
  static const card = Color(0xFF1A222F);
  static const cardAlt = Color(0xFF222C3B);
  static const border = Color(0xFF2A3546);
  static const accent = Color(0xFF3D7BFF);
  static const accentDim = Color(0xFF264A8C);
  static const onAccent = Color(0xFFFFFFFF);
  static const text = Color(0xFFE9EEF7);
  static const textMuted = Color(0xFF8B98AC);
  static const success = Color(0xFF3DD68C);
  static const warning = Color(0xFFE9A23B);
  static const danger = Color(0xFFFF6B6B);
}

const String kFontFamily = 'MiSans';

/// 统一字阶：数字/英文/中文都走内置 MiSans，避免系统字体观感不一致。
class AppText {
  static const display = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 27,
    fontWeight: FontWeight.w700,
    height: 1.2,
    letterSpacing: -0.4,
    color: AppColors.text,
  );
  static const title = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 19,
    fontWeight: FontWeight.w700,
    height: 1.3,
    color: AppColors.text,
  );
  static const subtitle = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 14,
    fontWeight: FontWeight.w400,
    height: 1.45,
    color: AppColors.textMuted,
  );
  static const body = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 14,
    fontWeight: FontWeight.w400,
    height: 1.45,
    color: AppColors.text,
  );
  static const bodyBold = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 14,
    fontWeight: FontWeight.w700,
    height: 1.4,
    color: AppColors.text,
  );
  static const caption = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 12,
    fontWeight: FontWeight.w400,
    height: 1.5,
    color: AppColors.textMuted,
  );
  static const label = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 12,
    fontWeight: FontWeight.w700,
    height: 1.4,
    letterSpacing: 0.6,
    color: AppColors.textMuted,
  );
  static const number = TextStyle(
    fontFamily: kFontFamily,
    fontSize: 13,
    fontWeight: FontWeight.w700,
    height: 1.3,
    color: AppColors.text,
  );
}

ThemeData appTheme() {
  final base = ThemeData.dark(useMaterial3: false);
  return base.copyWith(
    scaffoldBackgroundColor: AppColors.bg,
    primaryColor: AppColors.accent,
    colorScheme: const ColorScheme.dark(
      primary: AppColors.accent,
      onPrimary: AppColors.onAccent,
      surface: AppColors.card,
      onSurface: AppColors.text,
      secondary: AppColors.accent,
    ),
    dividerColor: AppColors.border,
    appBarTheme: const AppBarTheme(
      backgroundColor: AppColors.bg,
      elevation: 0,
      foregroundColor: AppColors.text,
      iconTheme: IconThemeData(color: AppColors.text),
    ),
    textTheme: const TextTheme(
      displaySmall: AppText.display,
      titleLarge: AppText.title,
      titleMedium: AppText.bodyBold,
      bodyLarge: AppText.body,
      bodyMedium: AppText.body,
      bodySmall: AppText.caption,
      labelLarge: AppText.bodyBold,
      labelSmall: AppText.caption,
    ),
    splashFactory: InkSparkle.splashFactory,
  );
}
