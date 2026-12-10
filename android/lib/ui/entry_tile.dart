import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_svg/flutter_svg.dart';

import '../models/entry_state.dart';
import '../models/launch_entry.dart';
import 'theme.dart';

/// data URL 的解码结果缓存，避免每次状态刷新都重新 base64 解码。
final Map<String, Uint8List> _iconBytesCache = <String, Uint8List>{};

class EntryTile extends StatelessWidget {
  final LaunchEntry entry;
  final VoidCallback onTap;

  const EntryTile({super.key, required this.entry, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final running = entry.state.isRunning;
    final busy = entry.state.isBusy;

    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(16),
        child: Container(
          decoration: BoxDecoration(
            color: running ? AppColors.cardAlt : AppColors.card,
            borderRadius: BorderRadius.circular(16),
            border: Border.all(
              color: running
                  ? AppColors.accent.withValues(alpha: 0.75)
                  : AppColors.border,
              width: running ? 1.4 : 1,
            ),
          ),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Container(
                width: 58,
                height: 58,
                decoration: BoxDecoration(
                  color: running
                      ? AppColors.accent.withValues(alpha: 0.14)
                      : AppColors.cardAlt,
                  borderRadius: BorderRadius.circular(15),
                  border: Border.all(
                    color: running
                        ? AppColors.accent.withValues(alpha: 0.45)
                        : AppColors.border,
                    width: 1,
                  ),
                ),
                child: Center(child: _icon(running)),
              ),
              const SizedBox(height: 11),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 8),
                child: Text(
                  entry.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.center,
                  style: AppText.bodyBold.copyWith(fontSize: 13),
                ),
              ),
              const SizedBox(height: 5),
              if (busy)
                const SizedBox(
                  width: 14,
                  height: 14,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: AppColors.accent,
                  ),
                )
              else
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      width: 6,
                      height: 6,
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        color: running ? AppColors.success : AppColors.textMuted,
                      ),
                    ),
                    const SizedBox(width: 5),
                    Text(
                      running ? '运行中' : '已停止',
                      style: AppText.caption.copyWith(fontSize: 11),
                    ),
                  ],
                ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _icon(bool running) {
    final Widget picture = entry.hasCustomIcon
        ? _customImage(running)
        : _defaultSvg(running);

    // 运行中：原色；停止：灰度 + 半透明（打开时彩色、关闭时灰色）。
    return Opacity(
      opacity: running ? 1 : 0.5,
      child: running
          ? picture
          : ColorFiltered(
              colorFilter: const ColorFilter.mode(
                Colors.grey,
                BlendMode.saturation,
              ),
              child: picture,
            ),
    );
  }

  Widget _customImage(bool running) {
    final comma = entry.icon.indexOf(',');
    if (comma < 0) return _defaultSvg(running);
    final b64 = entry.icon.substring(comma + 1);
    Uint8List? bytes;
    try {
      bytes = _iconBytesCache.putIfAbsent(b64, () => base64Decode(b64));
    } catch (_) {
      bytes = null;
    }
    if (bytes == null || bytes.isEmpty) return _defaultSvg(running);
    return Image.memory(
      bytes,
      width: 40,
      height: 40,
      fit: BoxFit.contain,
      filterQuality: FilterQuality.high,
      errorBuilder: (_, __, ___) => _defaultSvg(running),
    );
  }

  Widget _defaultSvg(bool running) {
    return SvgPicture.asset(
      entry.iconAsset,
      width: 30,
      height: 30,
      colorFilter: ColorFilter.mode(
        running ? AppColors.accent : AppColors.textMuted,
        BlendMode.srcIn,
      ),
    );
  }
}
