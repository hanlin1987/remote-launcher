class Host {
  final String id;
  final String name;

  /// 电脑局域网地址，如 "192.168.1.8:17890"
  final String address;
  final int colorValue;
  bool online;
  DateTime? lastSeen;

  Host({
    required this.id,
    required this.name,
    required this.address,
    required this.colorValue,
    this.online = false,
    this.lastSeen,
  });

  Host copyWith({String? name, String? address, bool? online, DateTime? lastSeen}) {
    return Host(
      id: id,
      name: name ?? this.name,
      address: address ?? this.address,
      colorValue: colorValue,
      online: online ?? this.online,
      lastSeen: lastSeen ?? this.lastSeen,
    );
  }

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'address': address,
        'colorValue': colorValue,
      };

  factory Host.fromJson(Map<String, dynamic> json) {
    return Host(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      address: (json['address'] ?? json['broker']) as String? ?? '',
      colorValue: json['colorValue'] as int? ?? 0xFF2E7BFF,
    );
  }
}
