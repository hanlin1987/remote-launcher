import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'protocol.dart';

/// 局域网直连服务：手机直接访问电脑托盘内置的 HTTP 服务。
/// 电脑端地址如 192.168.1.8:17890（同一 WiFi，无需 broker 与密钥）。
class HttpService {
  final Uri base;
  HttpClient? _client;

  HttpService(String address) : base = normalize(address);

  /// 把用户输入的地址规范化为 http://ip:port。
  /// 支持 "192.168.1.8"、"192.168.1.8:17890"、"http://192.168.1.8:17890"。
  static Uri normalize(String address) {
    var a = address.trim();
    if (!a.contains('://')) a = 'http://$a';
    var uri = Uri.tryParse(a);
    if (uri == null || uri.host.isEmpty) {
      throw FormatException('地址格式不正确：$address');
    }
    var port = uri.port;
    if (port == 0) port = 17890;
    return Uri(scheme: 'http', host: uri.host, port: port);
  }

  HttpClient _ensureClient() {
    _client ??= HttpClient()
      ..connectionTimeout = const Duration(seconds: 3);
    return _client!;
  }

  Future<Map<String, dynamic>> _postJson(
    String path,
    Map<String, dynamic> body,
  ) async {
    final client = _ensureClient();
    final request = await client.postUrl(base.resolve(path)).timeout(
          const Duration(seconds: 4),
        );
    request.headers.contentType = ContentType.json;
    request.write(jsonEncode(body));
    final response = await request.close().timeout(
          const Duration(seconds: 4),
        );
    final text = await response.transform(utf8.decoder).join();
    if (response.statusCode != 200) {
      throw HttpException('HTTP ${response.statusCode}');
    }
    final decoded = jsonDecode(text);
    if (decoded is Map<String, dynamic>) return decoded;
    return <String, dynamic>{};
  }

  /// 检查电脑是否在线。
  Future<bool> ping() async {
    try {
      final client = _ensureClient();
      final request = await client.getUrl(base.resolve('/ping')).timeout(
            const Duration(seconds: 3),
          );
      final response = await request.close().timeout(
            const Duration(seconds: 3),
          );
      final text = await response.transform(utf8.decoder).join();
      final data = jsonDecode(text);
      return data is Map<String, dynamic> && data['ok'] == true;
    } catch (_) {
      return false;
    }
  }

  /// 拉取电脑上所有条目及运行状态。
  Future<List<StateEvent>> fetchStates() async {
    final data = await _postJson('/state', {'type': 'state'});
    final list = data['states'];
    if (list is! List) return [];
    return list
        .whereType<Map>()
        .map((m) => StateEvent.fromJson(Map<String, dynamic>.from(m)))
        .toList();
  }

  /// 一次拉取条目状态 + 屏幕亮度（共用一个 /state 请求）。
  Future<HostSnapshot> fetchSnapshot() async {
    final data = await _postJson('/state', {'type': 'state'});
    final list = data['states'];
    final events = list is List
        ? list
            .whereType<Map>()
            .map((m) => StateEvent.fromJson(Map<String, dynamic>.from(m)))
            .toList()
        : <StateEvent>[];
    final b = data['brightness'];
    final brightness = b is Map<String, dynamic>
        ? BrightnessInfo.fromJson(b)
        : null;
    return HostSnapshot(events: events, brightness: brightness);
  }

  /// 读取屏幕亮度状态（value/supported/mode/note），不支持时返回 null。
  Future<BrightnessInfo?> fetchBrightness() async {
    final data = await _postJson('/state', {'type': 'state'});
    final b = data['brightness'];
    if (b is! Map<String, dynamic>) return null;
    return BrightnessInfo.fromJson(b);
  }

  /// 设置屏幕亮度（0-100）。
  Future<void> setBrightness(int value) async {
    await _postJson('/cmd', CommandBuilder.build(
      type: 'brightness',
      value: value.clamp(0, 100),
    ));
  }

  /// 发送 start/stop 指令，返回电脑回执事件。
  Future<List<StateEvent>> send(Map<String, dynamic> cmd) async {
    final data = await _postJson('/cmd', cmd);
    if (data.containsKey('states')) {
      final list = data['states'];
      if (list is List) {
        return list
            .whereType<Map>()
            .map((m) => StateEvent.fromJson(Map<String, dynamic>.from(m)))
            .toList();
      }
      return [];
    }
    return [StateEvent.fromJson(data)];
  }

  void close() {
    _client?.close(force: true);
    _client = null;
  }
}
