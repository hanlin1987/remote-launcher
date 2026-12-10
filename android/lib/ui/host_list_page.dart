import 'package:flutter/material.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:provider/provider.dart';

import '../models/host.dart';
import '../state/host_state_controller.dart';
import 'host_detail_page.dart';
import 'theme.dart';
import 'widgets.dart';

class HostListPage extends StatefulWidget {
  const HostListPage({super.key});

  @override
  State<HostListPage> createState() => _HostListPageState();
}

class _HostListPageState extends State<HostListPage> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      context.read<HostStateController>().initialize();
    });
  }

  @override
  Widget build(BuildContext context) {
    final controller = context.watch<HostStateController>();
    final hosts = controller.hosts;
    final online = controller.onlineCount;

    return Scaffold(
      backgroundColor: AppColors.bg,
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 22, 16, 36),
          children: [
            _header(context, hosts.length),
            const SizedBox(height: 22),

            // —— 状态卡片 ——
            AppCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SectionLabel(
                    '连接状态',
                    trailing: controller.checking
                        ? const StatusPill(label: '检测中', pending: true)
                        : StatusPill(
                            label: hosts.isEmpty
                                ? '未添加电脑'
                                : '$online / ${hosts.length} 台在线',
                            positive: online > 0,
                          ),
                  ),
                  const SizedBox(height: 12),
                  Text(
                    hosts.isEmpty
                        ? '添加一台电脑后，打开软件会自动检测它是否在线。'
                        : '打开软件会自动检测已添加的电脑；电脑上线后会自动恢复连接。',
                    style: AppText.body,
                  ),
                  const SizedBox(height: 16),
                  Row(
                    children: [
                      BlueButton(
                        label: '立即刷新',
                        icon: Icons.refresh_rounded,
                        filled: false,
                        compact: true,
                        onPressed: () =>
                            controller.refreshAll(showChecking: true),
                      ),
                      const Spacer(),
                      Text('每 4 秒自动刷新', style: AppText.caption),
                    ],
                  ),
                ],
              ),
            ),
            const SizedBox(height: 24),

            // —— 我的电脑 ——
            SectionLabel(
              '我的电脑',
              trailing: Text('${hosts.length} 台', style: AppText.caption),
            ),
            const SizedBox(height: 6),
            Text(
              '长按条目可拖动排序 · 点击进入查看程序',
              style: AppText.caption.copyWith(fontSize: 11),
            ),
            const SizedBox(height: 12),
            if (hosts.isEmpty)
              _EmptyHosts(onAdd: () => _showAddHostDialog(context))
            else
              ...hosts.map((host) => _draggableHost(context, controller, host)),
            const SizedBox(height: 24),

            // —— 如何连接 ——
            AppCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const SectionLabel('如何连接'),
                  const SizedBox(height: 16),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: _HowToItem(
                          title: '同一 WiFi',
                          desc: '手机与电脑连接同一个局域网，无需服务器或密钥',
                        ),
                      ),
                      Container(
                        width: 1,
                        height: 62,
                        margin: const EdgeInsets.symmetric(horizontal: 14),
                        color: AppColors.border,
                      ),
                      Expanded(
                        child: _HowToItem(
                          title: '电脑地址',
                          desc: '在电脑设置面板点「复制手机要填的地址」，粘贴到添加框',
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
            if (controller.message.isNotEmpty) ...[
              const SizedBox(height: 14),
              Text(
                controller.message,
                style: AppText.caption.copyWith(color: AppColors.accent),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _header(BuildContext context, int count) {
    return Row(
      children: [
        Container(
          width: 50,
          height: 50,
          decoration: BoxDecoration(
            color: AppColors.accent,
            borderRadius: BorderRadius.circular(15),
          ),
          child: Center(
            child: SvgPicture.asset(
              'assets/icons/桌面11.svg',
              width: 26,
              height: 26,
              colorFilter: const ColorFilter.mode(
                AppColors.onAccent,
                BlendMode.srcIn,
              ),
            ),
          ),
        ),
        const SizedBox(width: 13),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text('远程启动', style: AppText.display),
              const SizedBox(height: 3),
              Text(
                '手机远程启动 Windows 上的程序',
                style: AppText.caption.copyWith(fontSize: 12),
              ),
            ],
          ),
        ),
        BlueButton(
          label: '添加',
          icon: Icons.add_rounded,
          compact: true,
          onPressed: () => _showAddHostDialog(context),
        ),
      ],
    );
  }

  /// 用自定义拖拽替代 ReorderableListView：
  /// 拖拽反馈明确包一层深色 Material，避免长按时整屏变白。
  Widget _draggableHost(
    BuildContext context,
    HostStateController controller,
    Host host,
  ) {
    final width = MediaQuery.of(context).size.width - 32;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: LongPressDraggable<String>(
        data: host.id,
        delay: const Duration(milliseconds: 220),
        feedback: Material(
          color: Colors.transparent,
          elevation: 10,
          shadowColor: Colors.black.withValues(alpha: 0.55),
          borderRadius: BorderRadius.circular(16),
          child: SizedBox(
            width: width,
            child: _HostCard(host: host, dragging: true),
          ),
        ),
        childWhenDragging: Opacity(
          opacity: 0.25,
          child: _HostCard(host: host),
        ),
        child: DragTarget<String>(
          onWillAcceptWithDetails: (details) => details.data != host.id,
          onAcceptWithDetails: (details) {
            controller.reorderHostById(details.data, host.id);
          },
          builder: (context, candidates, rejected) {
            final hovered = candidates.isNotEmpty;
            return Material(
              color: Colors.transparent,
              child: InkWell(
                borderRadius: BorderRadius.circular(16),
                onTap: () {
                  controller.selectHost(host.id);
                  Navigator.of(context).push(
                    MaterialPageRoute(
                      builder: (_) => HostDetailPage(hostId: host.id),
                    ),
                  );
                },
                child: _HostCard(host: host, hovered: hovered),
              ),
            );
          },
        ),
      ),
    );
  }

  Future<void> _showAddHostDialog(BuildContext context) async {
    final controller = context.read<HostStateController>();
    final name = TextEditingController();
    final address = TextEditingController();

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
                  const Text('添加电脑', style: AppText.title),
                  const SizedBox(height: 8),
                  const Text(
                    '在电脑托盘的设置面板里点「复制手机要填的地址」，粘贴到这里即可。',
                    style: AppText.caption,
                  ),
                  const SizedBox(height: 20),
                  _field(label: '名称', controller: name, hint: '例如：客厅电脑'),
                  const SizedBox(height: 14),
                  _field(
                    label: '电脑地址',
                    controller: address,
                    hint: '如 192.168.1.8:17890',
                  ),
                  const SizedBox(height: 22),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.end,
                    children: [
                      TextButton(
                        onPressed: () => Navigator.of(dialogContext).pop(),
                        child: Text(
                          '取消',
                          style: AppText.body.copyWith(color: AppColors.textMuted),
                        ),
                      ),
                      const SizedBox(width: 10),
                      BlueButton(
                        label: '保存并检测',
                        onPressed: () async {
                          await controller.addHost(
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

  Widget _field({
    required String label,
    required TextEditingController controller,
    required String hint,
  }) {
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
}

class _HostCard extends StatelessWidget {
  final Host host;
  final bool dragging;
  final bool hovered;

  const _HostCard({
    required this.host,
    this.dragging = false,
    this.hovered = false,
  });

  @override
  Widget build(BuildContext context) {
    final highlight = dragging || hovered;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(15),
      decoration: BoxDecoration(
        color: dragging ? AppColors.cardAlt : AppColors.card,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(
          color: highlight ? AppColors.accent : AppColors.border,
          width: highlight ? 1.4 : 1,
        ),
      ),
      child: Row(
        children: [
          Container(
            width: 44,
            height: 44,
            decoration: BoxDecoration(
              color: host.online
                  ? AppColors.accent.withValues(alpha: 0.16)
                  : AppColors.cardAlt,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(
                color: host.online
                    ? AppColors.accent.withValues(alpha: 0.4)
                    : AppColors.border,
              ),
            ),
            child: Icon(
              Icons.computer_rounded,
              size: 22,
              color: host.online ? AppColors.accent : AppColors.textMuted,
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
                  style: AppText.title.copyWith(fontSize: 17),
                ),
                const SizedBox(height: 5),
                Text(
                  host.address.replaceFirst('http://', ''),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: AppText.caption.copyWith(fontSize: 11.5),
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          Column(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              StatusPill(
                label: host.online ? '在线' : '离线',
                positive: host.online,
              ),
              const SizedBox(height: 9),
              Icon(
                Icons.chevron_right_rounded,
                size: 20,
                color: AppColors.textMuted,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _HowToItem extends StatelessWidget {
  final String title;
  final String desc;

  const _HowToItem({required this.title, required this.desc});

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: AppText.bodyBold.copyWith(color: AppColors.accent, fontSize: 13),
        ),
        const SizedBox(height: 6),
        Text(desc, style: AppText.caption.copyWith(fontSize: 11.5)),
      ],
    );
  }
}

class _EmptyHosts extends StatelessWidget {
  final VoidCallback onAdd;

  const _EmptyHosts({required this.onAdd});

  @override
  Widget build(BuildContext context) {
    return AppCard(
      padding: const EdgeInsets.symmetric(vertical: 38, horizontal: 20),
      child: Column(
        children: [
          Container(
            width: 68,
            height: 68,
            decoration: BoxDecoration(
              color: AppColors.cardAlt,
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: AppColors.border),
            ),
            child: const Icon(
              Icons.computer_outlined,
              size: 32,
              color: AppColors.textMuted,
            ),
          ),
          const SizedBox(height: 18),
          const Text('还没有添加电脑', style: AppText.title),
          const SizedBox(height: 8),
          const Text(
            '添加后即可用手机远程启动 Windows 上的程序',
            textAlign: TextAlign.center,
            style: AppText.caption,
          ),
          const SizedBox(height: 22),
          BlueButton(label: '+ 添加电脑', icon: Icons.add_rounded, onPressed: onAdd),
        ],
      ),
    );
  }
}
