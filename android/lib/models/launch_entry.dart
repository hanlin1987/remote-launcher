import 'entry_state.dart';

class LaunchEntry {
  final String hostId;
  final String id;
  final String name;

  /// 本地兜底图标（PC 没指定 logo 时显示火箭）。
  final String iconAsset;

  /// PC 下发的图标：'data:image/png;base64,...' 表示自定义 logo；
  /// 其它值（如「桌面11.svg」）表示用兜底图标。
  final String icon;

  final String kind;
  final String closePolicy;
  EntryState state;
  int? pid;

  LaunchEntry({
    required this.hostId,
    required this.id,
    required this.name,
    required this.iconAsset,
    this.icon = '',
    required this.kind,
    required this.closePolicy,
    this.state = EntryState.stopped,
    this.pid,
  });

  bool get hasCustomIcon => icon.startsWith('data:image/');

  LaunchEntry copyWith({
    String? name,
    String? icon,
    String? kind,
    String? closePolicy,
    EntryState? state,
    int? pid,
    bool clearPid = false,
  }) {
    return LaunchEntry(
      hostId: hostId,
      id: id,
      name: name ?? this.name,
      iconAsset: iconAsset,
      icon: icon ?? this.icon,
      kind: kind ?? this.kind,
      closePolicy: closePolicy ?? this.closePolicy,
      state: state ?? this.state,
      pid: clearPid ? null : (pid ?? this.pid),
    );
  }
}
