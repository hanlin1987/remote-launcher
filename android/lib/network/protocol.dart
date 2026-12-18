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

class CommandBuilder {
  /// 构造指令。局域网直连无鉴权，仅需 type/entryId/reqId。
  static Map<String, dynamic> build({
    required String type,
    String entryId = '',
    String reqId = '',
  }) {
    return <String, dynamic>{
      'type': type,
      'entryId': entryId,
      'reqId': reqId,
      'nonce': _nonce(),
      'ts': DateTime.now().millisecondsSinceEpoch ~/ 1000,
    };
  }

  static String _nonce() {
    final random = Random.secure();
    final bytes = List<int>.generate(8, (_) => random.nextInt(256));
    return bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();
  }
}
