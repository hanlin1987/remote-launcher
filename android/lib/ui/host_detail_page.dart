import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../models/entry_state.dart';
import '../models/host.dart';
import '../network/protocol.dart';
import '../state/host_state_controller.dart';
import 'entry_tile.dart';
import 'theme.dart';
import 'widgets.dart';

class HostDetailPage extends StatefulWidget {
  final String hostId;

  const HostDetailPage({super.key, required this.hostId});

  @override
  State<HostDetailPage> createState() => _HostDetailPageState();
}

class _HostDetailPageState extends State<HostDetailPage> {
  int filter = 0;
  double? _brightnessDraft; // 正在拖动的亮度草稿值，松手才提交

  /// 亮度滑块当前显示值：拖动中优先用草稿，否则用服务端值。
  double _brightnessValue(BrightnessInfo? info) {
    if (_brightnessDraft != null) return _brightnessDraft!;
    return (info?.value ?? 100).toDouble();
  }

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) context.read<HostStateController>().refreshAll();
    });
  }

  @override
  Widget build(BuildContext context) {
    final controller = context.watch<HostStateController>();
    final Host? host = _findHost(controller);
    if (host == null) {
      return Scaffold(
        backgroundColor: AppColors.bg,
        body: const Center(
          child: Text('电脑已删除', style: AppText.body),
        ),
      );
    }
    final all = controller.entriesFor(widget.hostId);
    final running = all.where((e) => e.state.isRunning).length;
    var items = all;
    if (filter == 1) {
      items = items.where((e) => e.state.isRunning).toList();
    } else if (filter == 2) {
      items = items.where((e) => !e.state.isRunning).toList();
    }
    final canDrag = filter == 0;
    final tileSize = (MediaQuery.of(context).size.width - 42) / 2;

    return Scaffold(
      backgroundColor: AppColors.bg,
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 36),
          children: [
            // 顶栏：返回 + 管理
            Row(
              children: [
                Material(
                  color: Colors.transparent,
                  child: InkWell(
                    onTap: () => Navigator.of(context).pop(),
                    borderRadius: BorderRadius.circular(10),
                    child: Container(
                      width: 38,
                      height: 38,
                      decoration: BoxDecoration(
                        color: AppColors.card,
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(color: AppColors.border),
                      ),
                      child: const Icon(
                        Icons.arrow_back_ios_new_rounded,
                        size: 17,
                        color: AppColors.text,
                      ),
                    ),
                  ),
                ),
                const Spacer(),
                BlueButton(
                  label: '管理',
                  icon: Icons.tune_rounded,
                  filled: false,
                  compact: true,
                  onPressed: () =>
                      _showManageDialog(context, controller, host),
                ),
              ],
            ),
            const SizedBox(height: 22),

            // 主机名（放大）+ 电脑图标
            Row(
              children: [
                Container(
                  width: 48,
                  height: 48,
                  decoration: BoxDecoration(
                    color: AppColors.accent.withValues(alpha: 0.16),
                    borderRadius: BorderRadius.circular(15),
                    border: Border.all(
                      color: AppColors.accent.withValues(alpha: 0.4),
                    ),
                  ),
                  child: const Icon(
                    Icons.computer_rounded,
                    size: 24,
                    color: AppColors.accent,
                  ),
                ),
                const SizedBox(width: 13),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        host.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: AppText.display.copyWith(fontSize: 25),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        '主机 · ${host.address.replaceFirst('http://', '')}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: AppText.caption,
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 20),

            // 状态卡片：条目信息放在主机名下方
            AppCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SectionLabel(
                    '状态',
                    trailing: StatusPill(
                      label: host.online ? '电脑在线' : '电脑离线',
                      positive: host.online,
                      pending: controller.checking && !host.online,
                    ),
                  ),
                  const SizedBox(height: 12),
                  Text(
                    '${all.length} 个条目 · $running 个运行中 · ${all.length - running} 个已停止',
                    style: AppText.body,
                  ),
                  const SizedBox(height: 6),
                  Text(
                    host.online
                        ? '点击图标启动程序，再点一次关闭程序。'
                        : '电脑未响应，请确认托盘程序在运行且手机与电脑在同一 WiFi。',
                    style: AppText.caption,
                  ),
                ],
              ),
            ),
            const SizedBox(height: 18),

            // 屏幕亮度卡片：支持调节时给滑块，不支持时给说明。
            _buildBrightnessCard(controller, host.online, controller.brightnessOf(widget.hostId)),
            const SizedBox(height: 18),

            SegmentedBar(
              items: [
                '全部 ${all.length}',
                '运行中 $running',
                '已停止 ${all.length - running}',
              ],
              activeIndex: filter,
              onChanged: (i) => setState(() => filter = i),
            ),
            const SizedBox(height: 16),

            if (items.isEmpty)
              AppCard(
                padding: const EdgeInsets.symmetric(vertical: 36, horizontal: 20),
                child: Column(
                  children: [
                    const Icon(
                      Icons.apps_outlined,
                      size: 32,
                      color: AppColors.textMuted,
                    ),
                    const SizedBox(height: 14),
                    Text(
                      all.isEmpty
                          ? '这台电脑还没有添加程序'
                          : '没有符合条件的条目',
                      style: AppText.bodyBold,
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: 8),
                    const Text(
                      '在电脑端设置面板里点「浏览...」添加程序，\n也可以为它选择一个专属图标。',
                      textAlign: TextAlign.center,
                      style: AppText.caption,
                    ),
                  ],
                ),
              )
            else
              GridView.builder(
                shrinkWrap: true,
                physics: const NeverScrollableScrollPhysics(),
                gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
                  crossAxisCount: 2,
                  mainAxisSpacing: 10,
                  crossAxisSpacing: 10,
                  childAspectRatio: 1.0,
                ),
                itemCount: items.length,
                itemBuilder: (context, index) {
                  final entry = items[index];
                  final tile = EntryTile(
                    entry: entry,
                    onTap: () => controller.toggle(widget.hostId, entry.id),
                  );
                  if (!canDrag) return tile;
                  return LongPressDraggable<String>(
                    data: entry.id,
                    delay: const Duration(milliseconds: 220),
                    feedback: Material(
                      color: Colors.transparent,
                      elevation: 10,
                      shadowColor: Colors.black.withValues(alpha: 0.55),
                      borderRadius: BorderRadius.circular(16),
                      child: SizedBox(
                        width: tileSize,
                        height: tileSize,
                        child: EntryTile(entry: entry, onTap: () {}),
                      ),
                    ),
                    childWhenDragging: Opacity(opacity: 0.25, child: tile),
                    child: DragTarget<String>(
                      onWillAcceptWithDetails: (details) =>
                          details.data != entry.id,
                      onAcceptWithDetails: (details) {
                        controller.reorderEntries(
                          widget.hostId,
                          details.data,
                          entry.id,
                        );
                      },
                      builder: (context, candidates, rejected) {
                        final hovered = candidates.isNotEmpty;
                        return Container(
                          decoration: BoxDecoration(
                            borderRadius: BorderRadius.circular(16),
                            border: Border.all(
                              color: hovered
                                  ? AppColors.accent
                                  : Colors.transparent,
                              width: 1.5,
                            ),
                          ),
                          child: tile,
                        );
                      },
                    ),
                  );
                },
              ),

            if (canDrag && items.length > 1) ...[
              const SizedBox(height: 14),
              const Text(
                '长按图标可拖动排序 · 单击切换启停 · 彩色为运行，灰色为停止',
                textAlign: TextAlign.center,
                style: AppText.caption,
              ),
            ],
            const SizedBox(height: 20),

            AppCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const SectionLabel('自定义图标'),
                  const SizedBox(height: 12),
                  Text(
                    '在电脑端设置面板选中条目后点「选择图标...」指定一张图片（PNG / JPG / ICO 均可），'
                    '保存配置后手机会自动显示这个图标。',
                    style: AppText.caption,
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// 屏幕亮度卡片：滑块拖动时只更新本地草稿，松手才发命令。
  Widget _buildBrightnessCard(HostStateController controller, bool online, BrightnessInfo? info) {
    if (!online) return const SizedBox.shrink();
    if (info == null || !info.supported) {
      return AppCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const SectionLabel('屏幕亮度'),
            const SizedBox(height: 10),
            Text(
              info?.note.isNotEmpty == true
                  ? info!.note
                  : '这台电脑不支持软件调节亮度',
              style: AppText.caption,
            ),
          ],
        ),
      );
    }
    final value = _brightnessValue(info);
    return AppCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SectionLabel(
            '屏幕亮度',
            trailing: Text(
              '${value.round()}%',
              style: AppText.bodyBold.copyWith(color: AppColors.accent),
            ),
          ),
          const SizedBox(height: 6),
          Slider(
            value: value,
            min: 0,
            max: 100,
            divisions: 100,
            activeColor: AppColors.accent,
            onChanged: (v) => setState(() => _brightnessDraft = v),
            onChangeEnd: (v) async {
              await controller.setBrightness(widget.hostId, v.round());
              if (mounted) setState(() => _brightnessDraft = null);
            },
          ),
          const SizedBox(height: 2),
          Text(
            '${info.modeLabel} · 松手后生效',
            style: AppText.caption,
          ),
        ],
      ),
    );
  }

  Host? _findHost(HostStateController controller) {
    for (final h in controller.hosts) {
      if (h.id == widget.hostId) return h;
    }
    return null;
  }

  /// 管理弹窗：改名称 / 改地址 / 删除电脑。
  Future<void> _showManageDialog(
    BuildContext context,
    HostStateController controller,
    Host host,
  ) async {
    final name = TextEditingController(text: host.name);
    final address = TextEditingController(
      text: host.address.replaceFirst('http://', ''),
    );

    await showDialog<void>(
      context: context,
      builder: (dialogContext) {
        return Dialog(
          backgroundColor: AppColors.card,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(18),
            side: const BorderSide(color: AppColors.border),
          ),
          child: Padding(
            padding: const EdgeInsets.all(22),
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  const Text('管理这台电脑', style: AppText.title),
                  const SizedBox(height: 8),
                  const Text(
                    '修改名称或地址；删除只会移除手机上的配置。',
                    style: AppText.caption,
                  ),
                  const SizedBox(height: 20),
                  _manageField('名称', name, '例如：客厅电脑'),
                  const SizedBox(height: 14),
                  _manageField('电脑地址', address, '192.168.1.8:17890'),
                  const SizedBox(height: 22),
                  Row(
                    children: [
                      TextButton(
                        onPressed: () => _confirmDelete(
                          dialogContext,
                          controller,
                          host,
                        ),
                        child: Text(
                          '删除电脑',
                          style: AppText.body.copyWith(color: AppColors.danger),
                        ),
                      ),
                      const Spacer(),
                      TextButton(
                        onPressed: () => Navigator.of(dialogContext).pop(),
                        child: Text(
                          '取消',
                          style: AppText.body.copyWith(
                            color: AppColors.textMuted,
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      BlueButton(
                        label: '保存',
                        onPressed: () async {
                          await controller.updateHost(
                            host.id,
                            name: name.text,
                            address: address.text,
                          );
                          if (dialogContext.mounted) {
                            Navigator.of(dialogContext).pop();
                          }
                        },
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }

  Widget _manageField(
    String label,
    TextEditingController controller,
    String hint,
  ) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: AppText.label),
        const SizedBox(height: 8),
        TextField(
          controller: controller,
          style: AppText.body,
          decoration: InputDecoration(
            hintText: hint,
            hintStyle: AppText.caption,
            filled: true,
            fillColor: AppColors.cardAlt,
            contentPadding: const EdgeInsets.symmetric(
              horizontal: 14,
              vertical: 13,
            ),
            border: OutlineInputBorder(
              borderRadius: BorderRadius.circular(11),
              borderSide: const BorderSide(color: AppColors.border),
            ),
            enabledBorder: OutlineInputBorder(
              borderRadius: BorderRadius.circular(11),
              borderSide: const BorderSide(color: AppColors.border),
            ),
            focusedBorder: OutlineInputBorder(
              borderRadius: BorderRadius.circular(11),
              borderSide: const BorderSide(color: AppColors.accent, width: 1.4),
            ),
          ),
        ),
      ],
    );
  }

  Future<void> _confirmDelete(
    BuildContext dialogContext,
    HostStateController controller,
    Host host,
  ) async {
    final ok = await showDialog<bool>(
      context: dialogContext,
      builder: (confirmContext) => AlertDialog(
        backgroundColor: AppColors.card,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(18),
          side: const BorderSide(color: AppColors.border),
        ),
        title: const Text('删除这台电脑？', style: AppText.title),
        content: const Text(
          '只会删除手机上的配置，不影响电脑上的文件和程序。',
          style: AppText.caption,
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(confirmContext).pop(false),
            child: Text(
              '取消',
              style: AppText.body.copyWith(color: AppColors.textMuted),
            ),
          ),
          TextButton(
            onPressed: () => Navigator.of(confirmContext).pop(true),
            child: Text(
              '删除',
              style: AppText.body.copyWith(color: AppColors.danger),
            ),
          ),
        ],
      ),
    );
    if (ok == true && dialogContext.mounted) {
      Navigator.of(dialogContext).pop();
      await controller.removeHost(host.id);
      if (mounted) Navigator.of(context).pop();
    }
  }
}
