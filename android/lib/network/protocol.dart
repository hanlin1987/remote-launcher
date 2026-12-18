import 'dart:math';

class StateEvent {
  final String entryId;
  final String state;
  final int? pid;
  final String reqId;
  final String msg;
  final String name;
  final String kind;
  final String icon;
  final int ts;

  StateEvent({
    required this.entryId,
    required this.state,
    this.pid,
    this.reqId = '',
    this.msg = '',
    this.name = '',
    this.kind = '',
    this.icon = '',
    required this.ts,
  });

  factory StateEvent.fromJson(Map<String, dynamic> json) {
    return StateEvent(
      entryId: json['entryId'] ?? '',
      state: json['state'] ?? 'stopped',
      pid: json['pid'],
      reqId: json['reqId'] ?? '',
      msg: json['msg'] ?? '',
      name: json['name'] ?? '',
      kind: json['kind'] ?? '',
      icon: json['icon'] ?? '',
      ts: json['ts'] ?? 0,
    );
  }
}

/// 电脑屏幕亮度状态。
class BrightnessInfo {
  final int value;
  final bool supported;
  final String mode;
  final String note;

  BrightnessInfo({
    required this.value,
    required this.supported,
    required this.mode,
    required this.note,
  });

  factory BrightnessInfo.fromJson(Map<String, dynamic> json) {
    return BrightnessInfo(
      value: (json['value'] as num?)?.toInt() ?? 100,
      supported: json['supported'] == true,
      mode: json['mode'] ?? 'none',
      note: json['note'] ?? '',
    );
  }

  String get modeLabel => mode == 'wmi' ? '笔记本背光' : '软件调光（画面变暗）';
}

/// 一次 /state 拉取的完整快照。
class HostSnapshot {
  final List<StateEvent> events;
  final BrightnessInfo? brightness;

  HostSnapshot({required this.events, required this.brightness});
}

class CommandBuilder {
  /// 构造指令。局域网直连无鉴权，仅需 type/entryId/reqId。
  /// value 用于数值型命令（目前是 brightness）。
  static Map<String, dynamic> build({
    required String type,
    String entryId = '',
    String reqId = '',
    int? value,
  }) {
    final cmd = <String, dynamic>{
      'type': type,
      'entryId': entryId,
      'reqId': reqId,
      'nonce': _nonce(),
      'ts': DateTime.now().millisecondsSinceEpoch ~/ 1000,
    };
    if (value != null) cmd['value'] = value;
    return cmd;
  }

  static String _nonce() {
    final random = Random.secure();
    final bytes = List<int>.generate(8, (_) => random.nextInt(256));
    return bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();
  }
}
