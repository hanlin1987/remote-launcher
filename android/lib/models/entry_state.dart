enum EntryState {
  unknown,
  stopped,
  starting,
  running,
  stopping,
  error,
  offline;
}

extension EntryStateX on EntryState {
  String get wire => name;

  bool get isRunning => this == EntryState.running;
  bool get isBusy => this == EntryState.starting || this == EntryState.stopping;
  bool get isGray => !isRunning && !isBusy;
}

EntryState parseState(String? value) {
  if (value == null) return EntryState.unknown;
  return EntryState.values.firstWhere(
    (e) => e.name == value,
    orElse: () => EntryState.unknown,
  );
}
