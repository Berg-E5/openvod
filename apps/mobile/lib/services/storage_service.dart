import 'dart:convert';
import 'package:shared_preferences/shared_preferences.dart';
import '../config/app_config.dart';
import '../models/models.dart';

class StorageService {
  static const _kToken = 'ov_token';
  static const _kBaseUrl = 'ov_base_url';
  static const _kBackupDomains = 'ov_backup_domains';
  static const _kRecentWatches = 'ov_recent_watches';
  static const _kLocalFavs = 'ov_local_favs';
  static const _kSearchHistory = 'ov_search_history';
  static const _kDanmakuEnabled = 'ov_danmaku_enabled';

  late final SharedPreferences _prefs;

  Future<void> init() async {
    _prefs = await SharedPreferences.getInstance();
  }

  String get token => _prefs.getString(_kToken) ?? '';

  Future<void> setToken(String value) async {
    if (value.isEmpty) {
      await _prefs.remove(_kToken);
    } else {
      await _prefs.setString(_kToken, value);
    }
  }

  String get baseUrl {
    final stored = _prefs.getString(_kBaseUrl);
    if (stored != null && stored.trim().isNotEmpty) {
      return AppConfig.normalizeBaseUrl(stored);
    }
    return AppConfig.normalizeBaseUrl(AppConfig.defaultBaseUrl);
  }

  Future<void> setBaseUrl(String url) async {
    await _prefs.setString(_kBaseUrl, AppConfig.normalizeBaseUrl(url));
  }

  List<String> get backupDomains => _prefs.getStringList(_kBackupDomains) ?? const [];

  Future<void> setBackupDomains(List<String> domains) async {
    final cleaned = domains.map(AppConfig.normalizeBaseUrl).toSet().toList();
    await _prefs.setStringList(_kBackupDomains, cleaned);
  }

  bool get danmakuEnabled => _prefs.getBool(_kDanmakuEnabled) ?? true;

  Future<void> setDanmakuEnabled(bool enabled) async {
    await _prefs.setBool(_kDanmakuEnabled, enabled);
  }

  List<LocalWatchItem> getRecentWatches() {
    final raw = _prefs.getString(_kRecentWatches);
    if (raw == null || raw.isEmpty) return const [];
    try {
      final list = jsonDecode(raw);
      if (list is! List) return const [];
      return list.whereType<Map<String, dynamic>>().map(LocalWatchItem.fromJson).toList();
    } catch (_) {
      return const [];
    }
  }

  LocalWatchItem? findWatchByVideoId(int videoId) {
    for (final item in getRecentWatches()) {
      if (item.videoId == videoId) return item;
    }
    return null;
  }

  Future<void> saveRecentWatch(LocalWatchItem item) async {
    final list = getRecentWatches().where((e) => e.videoId != item.videoId).toList();
    list.insert(0, item);
    final trimmed = list.take(24).map((e) => e.toJson()).toList();
    await _prefs.setString(_kRecentWatches, jsonEncode(trimmed));
  }

  Future<void> removeRecentWatch(int videoId) async {
    final list = getRecentWatches().where((e) => e.videoId != videoId).map((e) => e.toJson()).toList();
    await _prefs.setString(_kRecentWatches, jsonEncode(list));
  }

  Future<void> clearRecentWatches() async {
    await _prefs.remove(_kRecentWatches);
  }

  List<LocalFavItem> getLocalFavorites() {
    final raw = _prefs.getString(_kLocalFavs);
    if (raw == null || raw.isEmpty) return const [];
    try {
      final list = jsonDecode(raw);
      if (list is! List) return const [];
      return list.whereType<Map<String, dynamic>>().map(LocalFavItem.fromJson).toList();
    } catch (_) {
      return const [];
    }
  }

  bool isLocalFavorite(int videoId) {
    return getLocalFavorites().any((e) => e.videoId == videoId);
  }

  Future<bool> toggleLocalFavorite(LocalFavItem item) async {
    final list = getLocalFavorites().toList();
    final idx = list.indexWhere((e) => e.videoId == item.videoId);
    bool fav;
    if (idx >= 0) {
      list.removeAt(idx);
      fav = false;
    } else {
      list.insert(0, item);
      fav = true;
    }
    await _prefs.setString(_kLocalFavs, jsonEncode(list.map((e) => e.toJson()).toList()));
    return fav;
  }

  List<String> getSearchHistory() => _prefs.getStringList(_kSearchHistory) ?? const [];

  Future<void> addSearchHistory(String kw) async {
    final q = kw.trim();
    if (q.isEmpty) return;
    final list = getSearchHistory().where((e) => e != q).toList();
    list.insert(0, q);
    await _prefs.setStringList(_kSearchHistory, list.take(12).toList());
  }

  Future<void> clearSearchHistory() async {
    await _prefs.remove(_kSearchHistory);
  }
}
