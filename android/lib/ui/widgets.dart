import 'package:flutter/material.dart';

import 'theme.dart';

/// 统一卡片：深蓝底 + 细描边 + 大圆角（参考 Extendo 的分块面板）。
class AppCard extends StatelessWidget {
  final Widget child;
  final EdgeInsetsGeometry padding;
  final Color? color;
  final double radius;

  const AppCard({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.all(18),
    this.color,
    this.radius = 16,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: padding,
      decoration: BoxDecoration(
        color: color ?? AppColors.card,
        borderRadius: BorderRadius.circular(radius),
        border: Border.all(color: AppColors.border, width: 1),
      ),
      child: child,
    );
  }
}

/// 卡片里的小节标题，例如「状态」「我的电脑」。
class SectionLabel extends StatelessWidget {
  final String text;
  final Widget? trailing;

  const SectionLabel(this.text, {super.key, this.trailing});

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Text(text, style: AppText.label),
        if (trailing != null) ...[const Spacer(), trailing!],
      ],
    );
  }
}

/// 状态胶囊：绿点=在线，灰点=离线，橙点=检测中。
class StatusPill extends StatelessWidget {
  final String label;
  final bool positive;
  final bool pending;

  const StatusPill({
    super.key,
    required this.label,
    this.positive = false,
    this.pending = false,
  });

  @override
  Widget build(BuildContext context) {
    final color = pending
        ? AppColors.warning
        : (positive ? AppColors.success : AppColors.textMuted);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.10),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.28), width: 1),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 7,
            height: 7,
            decoration: BoxDecoration(shape: BoxShape.circle, color: color),
          ),
          const SizedBox(width: 6),
          Text(
            label,
            style: AppText.caption.copyWith(
              color: color,
              fontWeight: FontWeight.w700,
              fontSize: 11,
            ),
          ),
        ],
      ),
    );
  }
}

/// 蓝色主按钮（胶囊或圆角矩形）。
class BlueButton extends StatelessWidget {
  final String label;
  final VoidCallback onPressed;
  final IconData? icon;
  final bool filled;
  final bool compact;

  const BlueButton({
    super.key,
    required this.label,
    required this.onPressed,
    this.icon,
    this.filled = true,
    this.compact = false,
  });

  @override
  Widget build(BuildContext context) {
    final child = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (icon != null) ...[
          Icon(icon, size: 16, color: filled ? AppColors.onAccent : AppColors.accent),
          const SizedBox(width: 6),
        ],
        Text(
          label,
          style: AppText.bodyBold.copyWith(
            fontSize: compact ? 12 : 13,
            color: filled ? AppColors.onAccent : AppColors.accent,
          ),
        ),
      ],
    );
    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onPressed,
        borderRadius: BorderRadius.circular(compact ? 999 : 10),
        child: Ink(
          padding: EdgeInsets.symmetric(
            horizontal: compact ? 14 : 18,
            vertical: compact ? 8 : 11,
          ),
          decoration: BoxDecoration(
            color: filled ? AppColors.accent : AppColors.cardAlt,
            borderRadius: BorderRadius.circular(compact ? 999 : 10),
            border: Border.all(
              color: filled ? AppColors.accent : AppColors.border,
              width: 1,
            ),
          ),
          child: child,
        ),
      ),
    );
  }
}

/// 分段切换条（全部 / 运行中 / 已停止）。
class SegmentedBar extends StatelessWidget {
  final List<String> items;
  final int activeIndex;
  final ValueChanged<int> onChanged;

  const SegmentedBar({
    super.key,
    required this.items,
    required this.activeIndex,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(4),
      decoration: BoxDecoration(
        color: AppColors.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: AppColors.border, width: 1),
      ),
      child: Row(
        children: List.generate(items.length, (i) {
          final active = i == activeIndex;
          return Expanded(
            child: Padding(
              padding: EdgeInsets.only(left: i == 0 ? 0 : 4),
              child: Material(
                color: Colors.transparent,
                child: InkWell(
                  onTap: () => onChanged(i),
                  borderRadius: BorderRadius.circular(9),
                  child: Container(
                    height: 38,
                    alignment: Alignment.center,
                    decoration: BoxDecoration(
                      color: active ? AppColors.accent : Colors.transparent,
                      borderRadius: BorderRadius.circular(9),
                    ),
                    child: Text(
                      items[i],
                      style: AppText.bodyBold.copyWith(
                        fontSize: 13,
                        color: active ? AppColors.onAccent : AppColors.textMuted,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          );
        }),
      ),
    );
  }
}
