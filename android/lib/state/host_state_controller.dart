import 'dart:async';
import 'dart:convert';

import 'package:flutter/widgets.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/entry_state.dart';
import '../models/host.dart';
import '../models/launch_entry.dart';
import '../network/http_service.dart';
import '../network/protocol.dart';

/// 状态以 Windows 电脑为唯一真相源：
/// 手机通过局域网直连拉取条目与运行状态，点击只发指令。
///
/// 打开软件 / 从后台回到前台 / 每 4 秒都会自动检测电脑是否在线。
class HostStateController extends ChangeNotifier with WidgetsBindingObserver {
  final List<Host> _hosts = <Host>[];
  final List<LaunchEntry> _entries = <LaunchEntry>[];
  final Map<String, HttpService> _services = <String, HttpService>{};
  final Set<String> _probing = <String>{};
  final Map<String, List<String>> _entryOrders = <String, List<String>>{};
  final Map<String, BrightnessInfo> _brightness = <String, BrightnessInfo>{};

  SharedPreferences? _prefs;
  Timer? _pollTimer;
  String? selectedHostId;
  String message = '';
  bool initialized = false;
  bool checking = false;

  static const String _hostsKey = 'remote_launcher.hosts';
  static const String _entryOrderPrefix = 'remote_launcher.entry_order.';

  List<Host> get hosts => List.unmodifiable(_hosts);
  List<LaunchEntry> get entries => List.unmodifiable(_entries);

  /// 某台电脑的屏幕亮度状态（没有则不支持）。
  BrightnessInfo? brightnessOf(String hostId) => _brightness[hostId];

  int get onlineCount => _hosts.where((h) => h.online).length;

  List<LaunchEntry> entriesFor(String hostId) {
    return _entries.where((e) => e.hostId == hostId).toList();
  }

  Future<void> initialize() async {
    if (initialized) return;
    initialized = true;
    _prefs = await SharedPreferences.getInstance();
    await _load();
    WidgetsBinding.instance.addObserver(this);
    checking = true;
    notifyListeners();

    // 启动即检测一次，之后持续轮询（含离线电脑，上线后会自动恢复）。
    await refreshAll();
    checking = false;
    notifyListeners();
    _pollTimer = Timer.periodic(
      const Duration(seconds: 4),
      (_) => refreshAll(),
    );
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      refreshAll(showChecking: true);
    }
  }

  /// 检测所有电脑：ping + 拉取条目。离线电脑也会持续重试。
  Future<void> refreshAll({bool showChecking = false}) async {
    if (showChecking) {
      checking = true;
      notifyListeners();
    }
    if (_hosts.isNotEmpty) {
      await Future.wait(_hosts.map(_probeHost));
    }
    if (showChecking) checking = false;
    notifyListeners();
  }

  Future<void> _probeHost(Host host) async {
    if (_probing.contains(host.id)) return;
    _probing.add(host.id);
    try {
      final service =
          _services.putIfAbsent(host.id, () => HttpService(host.address));
      final ok = await service.ping();
      applyStatus(host.id, ok);
      if (ok) {
        try {
          final snap = await service.fetchSnapshot();
          applyEvents(host.id, snap.events);
          if (snap.brightness != null) {
            _brightness[host.id] = snap.brightness!;
          } else {
            _brightness.remove(host.id);
          }
        } catch (_) {
          applyStatus(host.id, false);
        }
      }
    } finally {
      _probing.remove(host.id);
    }
  }

  Future<void> _load() async {
    final prefs = _prefs!;
    final hostText = prefs.getString(_hostsKey);
    if (hostText != null && hostText.isNotEmpty) {
      try {
        final decoded = jsonDecode(hostText) as List<dynamic>;
        for (final item in decoded) {
          if (item is Map<String, dynamic>) {
            final host = Host.fromJson(item);
            if (host.id.isNotEmpty && host.address.isNotEmpty) {
              _hosts.add(host);
            }
          }
        }
      } catch (_) {
        await prefs.remove(_hostsKey);
      }
    }
    for (final host in _hosts) {
      final orderText = prefs.getString(_entryOrderPrefix + host.id);
      if (orderText != null && orderText.isNotEmpty) {
        try {
          final decoded = jsonDecode(orderText) as List<dynamic>;
          _entryOrders[host.id] = decoded.cast<String>();
        } catch (_) {
          _entryOrders.remove(host.id);
        }
      }
    }
  }

  Future<void> _persist() async {
    final prefs = _prefs;
    if (prefs == null) return;
    await prefs.setString(
      _hostsKey,
      jsonEncode(_hosts.map((h) => h.toJson()).toList()),
    );
  }

  Future<void> addHost({
    required String name,
    required String address,
  }) async {
    final cleanName = name.trim();
    final cleanAddress = address.trim();
    if (cleanName.isEmpty || cleanAddress.isEmpty) {
      message = '名称和电脑地址都不能为空';
      notifyListeners();
      return;
    }
    Uri normalized;
    try {
      normalized = HttpService.normalize(cleanAddress);
    } on FormatException catch (e) {
      message = e.message;
      notifyListeners();
      return;
    }

    final host = Host(
      id: 'host_${DateTime.now().millisecondsSinceEpoch}',
      name: cleanName,
      address: normalized.toString(),
      colorValue: 0xFF3D7BFF,
    );
    _hosts.add(host);
    message = '已添加 ${host.name}，正在检测在线状态';
    await _persist();
    await _probeHost(host);
    notifyListeners();
  }

  Future<void> removeHost(String hostId) async {
    _services.remove(hostId)?.close();
    _hosts.removeWhere((h) => h.id == hostId);
    _entries.removeWhere((e) => e.hostId == hostId);
    _entryOrders.remove(hostId);
    if (selectedHostId == hostId) selectedHostId = null;
    message = '已删除电脑';
    if (_prefs != null) {
      await _prefs!.remove(_entryOrderPrefix + hostId);
    }
    await _persist();
    notifyListeners();
  }

  /// 长按拖动后重新排序电脑列表（首页）。
  Future<void> reorderHosts(int oldIndex, int newIndex) async {
    if (newIndex > oldIndex) newIndex -= 1;
    if (oldIndex < 0 || oldIndex >= _hosts.length || newIndex < 0) return;
    if (newIndex > _hosts.length) newIndex = _hosts.length;
    final host = _hosts.removeAt(oldIndex);
    _hosts.insert(newIndex, host);
    await _persist();
    notifyListeners();
  }

  /// 自定义拖拽排序：把 fromId 移动到 toId 所在的槽位。
  Future<void> reorderHostById(String fromId, String toId) async {
    if (fromId == toId) return;
    final from = _hosts.indexWhere((h) => h.id == fromId);
    final to = _hosts.indexWhere((h) => h.id == toId);
    if (from < 0 || to < 0) return;
    final host = _hosts.removeAt(from);
    _hosts.insert(to, host);
    await _persist();
    notifyListeners();
  }

  /// 长按拖动后重新排序某台电脑的条目（图标网格）。
  Future<void> reorderEntries(String hostId, String fromId, String toId) async {
    if (fromId == toId) return;
    final ids =
        _entries.where((e) => e.hostId == hostId).map((e) => e.id).toList();
    final from = ids.indexOf(fromId);
    final to = ids.indexOf(toId);
    if (from < 0 || to < 0) return;
    ids.removeAt(from);
    ids.insert(to, fromId);
    _entryOrders[hostId] = ids;
    _applyEntryOrder(hostId, ids);
    final prefs = _prefs;
    if (prefs != null) {
      await prefs.setString(_entryOrderPrefix + hostId, jsonEncode(ids));
    }
    notifyListeners();
  }

  void _applyEntryOrder(String hostId, List<String> ids) {
    final byId = <String, LaunchEntry>{
      for (final e in _entries.where((e) => e.hostId == hostId)) e.id: e,
    };
    final ordered = <LaunchEntry>[];
    for (final id in ids) {
      final e = byId.remove(id);
      if (e != null) ordered.add(e);
    }
    ordered.addAll(byId.values);
    final others = _entries.where((e) => e.hostId != hostId).toList();
    _entries
      ..clear()
      ..addAll([...ordered, ...others]);
  }

  /// 修改电脑名称/地址（管理按钮），地址变化后自动重连。
  Future<void> updateHost(
    String hostId, {
    required String name,
    required String address,
  }) async {
    final cleanName = name.trim();
    final cleanAddress = address.trim();
    if (cleanName.isEmpty || cleanAddress.isEmpty) {
      message = '名称和电脑地址都不能为空';
      notifyListeners();
      return;
    }
    Uri normalized;
    try {
      normalized = HttpService.normalize(cleanAddress);
    } on FormatException catch (e) {
      message = e.message;
      notifyListeners();
      return;
    }
    final index = _hosts.indexWhere((h) => h.id == hostId);
    if (index < 0) return;
    final addressChanged = _hosts[index].address != normalized.toString();
    _hosts[index] = _hosts[index].copyWith(
      name: cleanName,
      address: normalized.toString(),
    );
    await _persist();
    message = '已保存修改';
    if (addressChanged) {
      _services.remove(hostId)?.close();
      await _probeHost(_hosts[index]);
    }
    notifyListeners();
  }

  Future<void> reconnect(String hostId) async {
    _services.remove(hostId)?.close();
    final index = _hosts.indexWhere((h) => h.id == hostId);
    if (index >= 0) {
      await _probeHost(_hosts[index]);
      notifyListeners();
    }
  }

  void selectHost(String id) {
    selectedHostId = id;
    notifyListeners();
  }

  void applyStatus(String hostId, bool online) {
    final index = _hosts.indexWhere((h) => h.id == hostId);
    if (index < 0) return;
    if (_hosts[index].online == online && _hosts[index].lastSeen != null) return;
    _hosts[index] = _hosts[index].copyWith(
      online: online,
      lastSeen: DateTime.now(),
    );
  }

  /// 用 PC 的最新清单对齐手机条目：新增、改名、换图标、删除残留都会同步。
  /// [reconcile] = false 时只更新状态（用于 start/stop 的单条回执）。
  void applyEvents(
    String hostId,
    List<StateEvent> events, {
    bool reconcile = true,
  }) {
    var changed = false;
    final validIds = <String>{};
    for (final ev in events) {
      if (ev.entryId.isEmpty) continue;
      validIds.add(ev.entryId);
      final index = _entries.indexWhere(
        (e) => e.hostId == hostId && e.id == ev.entryId,
      );
      final name = ev.name.isNotEmpty ? ev.name : ev.entryId;
      final kind = ev.kind.isNotEmpty ? ev.kind : 'exe';
      final state = parseState(ev.state);
      final newPid = ev.pid ?? 0;
      if (index < 0) {
        _entries.add(
          LaunchEntry(
            hostId: hostId,
            id: ev.entryId,
            name: name,
            iconAsset: 'assets/icons/桌面11.svg',
            icon: ev.icon,
            kind: kind,
            closePolicy: 'tree',
            state: state,
            pid: newPid == 0 ? null : newPid,
          ),
        );
        changed = true;
      } else {
        final old = _entries[index];
        final oldPid = old.pid ?? 0;
        // 单条回执不带 name/kind/icon，回退用本地已有值，避免闪成 ID/丢图标。
        final newName = ev.name.isNotEmpty ? name : old.name;
        final newKind = ev.kind.isNotEmpty ? kind : old.kind;
        final newIcon = ev.icon.isNotEmpty ? ev.icon : old.icon;
        if (old.state != state ||
            oldPid != newPid ||
            old.name != newName ||
            old.kind != newKind ||
            old.icon != newIcon) {
          _entries[index] = old.copyWith(
            state: state,
            pid: newPid,
            clearPid: newPid == 0,
            name: newName,
            kind: newKind,
            icon: newIcon,
          );
          changed = true;
        }
      }
    }
    // PC 已删除（或一个条目都没有了）的残留，手机端同步移除。
    if (reconcile) {
      final before = _entries.length;
      _entries.removeWhere(
        (e) => e.hostId == hostId && !validIds.contains(e.id),
      );
      if (_entries.length != before) changed = true;
    }

    if (changed) {
      final order = _entryOrders[hostId];
      if (order != null) {
        _applyEntryOrder(hostId, order);
      }
      notifyListeners();
    }
  }

  Future<void> toggle(String hostId, String entryId) async {
    final hostIndex = _hosts.indexWhere((h) => h.id == hostId);
    if (hostIndex < 0) return;
    final host = _hosts[hostIndex];
    if (!host.online) {
      message = '电脑离线，正在自动重试连接';
      notifyListeners();
      await _probeHost(host);
      return;
    }

    final index = _entries.indexWhere(
      (e) => e.hostId == hostId && e.id == entryId,
    );
    if (index < 0) return;
    final entry = _entries[index];
    if (entry.state.isBusy) return;

    final shouldStart = !entry.state.isRunning;
    final busy = shouldStart ? EntryState.starting : EntryState.stopping;
    _entries[index] = entry.copyWith(state: busy);
    notifyListeners();

    final service = _services[hostId];
    if (service == null) return;
    try {
      final events = await service.send(
        CommandBuilder.build(
          type: shouldStart ? 'start' : 'stop',
          entryId: entryId,
          reqId: 'req_${DateTime.now().microsecondsSinceEpoch}',
        ),
      );
      applyEvents(hostId, events, reconcile: false);
    } catch (_) {
      _entries[index] = _entries[index].copyWith(
        state: shouldStart ? EntryState.error : EntryState.stopped,
        clearPid: true,
      );
      message = '指令发送失败，请检查 WiFi';
    }
    notifyListeners();
    await _probeHost(host);
  }

  /// 设置某台电脑的屏幕亮度。乐观更新本地值，失败则回退并提示。
  Future<void> setBrightness(String hostId, int value) async {
    final service = _services[hostId];
    if (service == null) return;
    final previous = _brightness[hostId];
    if (previous == null) return;

    _brightness[hostId] = BrightnessInfo(
      value: value.clamp(0, 100),
      supported: previous.supported,
      mode: previous.mode,
      note: previous.note,
    );
    notifyListeners();

    try {
      await service.setBrightness(value);
      message = '亮度已调节';
    } catch (_) {
      if (previous != null) _brightness[hostId] = previous;
      message = '亮度调节失败，请检查 WiFi';
    }
    notifyListeners();
    // 回读真实值，避免本地与实际不一致。
    await _probeHost(_hosts.firstWhere(
      (h) => h.id == hostId,
      orElse: () => _hosts.first,
    ));
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    for (final service in _services.values) {
      service.close();
    }
    super.dispose();
  }
}
