class AppConfig {
  /// Default backend base URL; can be overridden at compile time via:
  /// `flutter build apk --release --dart-define=API_BASE_URL=https://lumavod.com`
  static const String defaultBaseUrl = String.fromEnvironment(
    'API_BASE_URL',
    defaultValue: 'https://lumavod.com',
  );

  static const String defaultAppName = String.fromEnvironment(
    'APP_NAME',
    defaultValue: '光影点播',
  );

  static const String appVersion = String.fromEnvironment(
    'APP_VERSION',
    defaultValue: '2.2.0',
  );

  static String normalizeBaseUrl(String raw) {
    var trimmed = raw.trim();
    if (trimmed.isEmpty) return defaultBaseUrl;
    if (!trimmed.startsWith('http://') && !trimmed.startsWith('https://')) {
      trimmed = 'https://$trimmed';
    }
    while (trimmed.endsWith('/')) {
      trimmed = trimmed.substring(0, trimmed.length - 1);
    }
    return trimmed;
  }

  /// Compares dotted semantic versions (e.g. "2.2.1" > "2.2.0").
  static bool isNewerVersion(String remote, String local) {
    final r = _parseVer(remote);
    final l = _parseVer(local);
    final maxLen = r.length > l.length ? r.length : l.length;
    for (var i = 0; i < maxLen; i++) {
      final rv = i < r.length ? r[i] : 0;
      final lv = i < l.length ? l[i] : 0;
      if (rv > lv) return true;
      if (rv < lv) return false;
    }
    return false;
  }

  static List<int> _parseVer(String v) {
    final clean = v.trim().replaceFirst(RegExp(r'^[vV]'), '').split('+').first.split('-').first;
    return clean.split('.').map((p) => int.tryParse(p) ?? 0).toList();
  }
}
