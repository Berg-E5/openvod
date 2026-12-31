import 'package:dio/dio.dart';
import '../models/models.dart';
import 'storage_service.dart';

class ApiException implements Exception {
  final String message;
  final int? statusCode;
  final int? apiCode;

  ApiException(this.message, {this.statusCode, this.apiCode});

  @override
  String toString() => message;
}

class OpenVodApiClient {
  final StorageService storage;
  late final Dio _dio;

  OpenVodApiClient(this.storage) {
    _dio = Dio(
      BaseOptions(
        connectTimeout: Duration(seconds: 12),
        receiveTimeout: Duration(seconds: 18),
        headers: {
          'Accept': 'application/json',
          'User-Agent': 'OpenVOD-Flutter/2.2.0',
        },
        validateStatus: (status) => status != null && status < 500,
      ),
    );
  }

  String get baseUrl => storage.baseUrl;

  Map<String, String> _authHeaders() {
    final tok = storage.token;
    if (tok.isEmpty) return const {};
    return {'Authorization': 'Bearer $tok'};
  }

  Future<dynamic> _request(
    String method,
    String path, {
    Map<String, dynamic>? query,
    dynamic data,
    bool allowDomainFailover = true,
  }) async {
    final domains = <String>[storage.baseUrl, ...storage.backupDomains].toSet().toList();
    Object? lastError;

    for (var i = 0; i < domains.length; i++) {
      final host = domains[i];
      try {
        final res = await _dio.request<dynamic>(
          '$host/api/v1$path',
          queryParameters: query,
          data: data,
          options: Options(method: method, headers: _authHeaders()),
        );
        final status = res.statusCode ?? 500;
        final body = res.data;
        if (body is Map<String, dynamic>) {
          final code = body['code'];
          if (status >= 200 && status < 300 && code == 0) {
            if (i > 0) {
              // Promote reachable backup domain to active baseUrl
              await storage.setBaseUrl(host);
            }
            return body['data'];
          }
          final msg = (body['message'] ?? '请求失败 ($status)').toString();
          if (status == 401) {
            await storage.setToken('');
          }
          throw ApiException(msg, statusCode: status, apiCode: code is int ? code : null);
        }
        throw ApiException('服务器返回了异常响应 ($status)', statusCode: status);
      } on ApiException {
        rethrow;
      } catch (e) {
        lastError = e;
        if (!allowDomainFailover || i == domains.length - 1) {
          throw ApiException('网络连接失败，请检查网络或切换服务器节点');
        }
      }
    }
    throw ApiException(lastError?.toString() ?? '网络请求失败');
  }

  Future<AppRemoteConfig?> getAppConfig() async {
    try {
      final d = await _request('GET', '/public/app/config');
      if (d is Map<String, dynamic>) {
        final cfg = AppRemoteConfig.fromJson(d);
        if (cfg.backupDomains.isNotEmpty) {
          await storage.setBackupDomains(cfg.backupDomains);
        }
        return cfg;
      }
    } catch (_) {}
    return null;
  }

  Future<List<CategoryModel>> getCategories() async {
    final d = await _request('GET', '/public/bootstrap');
    if (d is Map<String, dynamic>) {
      final cats = (d['categories'] as List?) ?? const [];
      return cats.whereType<Map<String, dynamic>>().map(CategoryModel.fromJson).toList();
    }
    return const [];
  }

  Future<HomeData> getHome() async {
    final d = await _request('GET', '/public/home');
    return HomeData.fromJson((d as Map<String, dynamic>?) ?? const {});
  }

  Future<({List<VideoItem> items, int page, int totalPages, int total})> listVideos({
    String categorySlug = '',
    String keyword = '',
    String sort = 'latest',
    int page = 1,
    int pageSize = 24,
  }) async {
    final q = <String, dynamic>{
      'page': page,
      'page_size': pageSize,
      'sort': sort,
    };
    if (categorySlug.isNotEmpty) q['category'] = categorySlug;
    if (keyword.isNotEmpty) q['q'] = keyword;
    final d = await _request('GET', '/public/videos', query: q);
    final m = (d as Map<String, dynamic>?) ?? const {};
    final items = ((m['items'] as List?) ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(VideoItem.fromJson)
        .toList();
    final pag = (m['pagination'] as Map<String, dynamic>?) ?? const {};
    return (
      items: items,
      page: (pag['page'] as num?)?.toInt() ?? page,
      totalPages: (pag['total_pages'] as num?)?.toInt() ?? 1,
      total: (pag['total'] as num?)?.toInt() ?? items.length,
    );
  }

  Future<List<VideoItem>> getRankings({String period = 'week'}) async {
    final d = await _request('GET', '/public/rankings', query: {'period': period});
    if (d is Map<String, dynamic>) {
      final raw = (d['overall'] as List?) ?? (d['items'] as List?) ?? const [];
      return raw.whereType<Map<String, dynamic>>().map(VideoItem.fromJson).toList();
    }
    return const [];
  }

  Future<List<String>> getHotSearches() async {
    try {
      final d = await _request('GET', '/public/hot-searches');
      if (d is Map<String, dynamic>) {
        final list = (d['items'] as List?) ?? const [];
        return list
            .whereType<Map<String, dynamic>>()
            .map((e) => (e['keyword'] ?? '').toString().trim())
            .where((e) => e.isNotEmpty)
            .toList();
      }
    } catch (_) {}
    return const [];
  }

  Future<VideoDetail> getVideoDetail(String slug) async {
    final d = await _request('GET', '/public/videos/${Uri.encodeComponent(slug)}');
    return VideoDetail.fromJson((d as Map<String, dynamic>?) ?? const {});
  }

  Future<PlayManifest> resolvePlayback(int episodeId) async {
    final d = await _request('GET', '/public/play/$episodeId');
    return PlayManifest.fromJson((d as Map<String, dynamic>?) ?? const {});
  }

  Future<List<DanmakuItem>> listDanmaku(int episodeId) async {
    try {
      final d = await _request('GET', '/public/danmaku', query: {'episode_id': episodeId});
      if (d is Map<String, dynamic>) {
        final items = (d['items'] as List?) ?? const [];
        return items.whereType<Map<String, dynamic>>().map(DanmakuItem.fromJson).toList();
      }
    } catch (_) {}
    return const [];
  }

  Future<void> postDanmaku({
    required int episodeId,
    required double timeOffset,
    required String content,
    String color = '#FFFFFF',
  }) async {
    await _request(
      'POST',
      '/public/danmaku',
      data: {
        'episode_id': episodeId,
        'time_offset': timeOffset,
        'color': color,
        'mode': 0,
        'content': content,
      },
      allowDomainFailover: false,
    );
  }

  Future<List<CommentItem>> listComments(int videoId) async {
    try {
      final d = await _request('GET', '/public/comments', query: {'video_id': videoId});
      if (d is Map<String, dynamic>) {
        final items = (d['items'] as List?) ?? const [];
        return items.whereType<Map<String, dynamic>>().map(CommentItem.fromJson).toList();
      }
    } catch (_) {}
    return const [];
  }

  Future<void> postComment({
    required int videoId,
    required String content,
    String authorName = '',
    int rating = 0,
  }) async {
    await _request(
      'POST',
      '/public/comments',
      data: {
        'video_id': videoId,
        'author_name': authorName,
        'rating': rating,
        'content': content,
      },
      allowDomainFailover: false,
    );
  }

  Future<({int upCount, int downCount})> voteVideo(int videoId, String dir) async {
    final d = await _request(
      'POST',
      '/public/videos/$videoId/vote',
      data: {'dir': dir},
      allowDomainFailover: false,
    );
    final m = (d as Map<String, dynamic>?) ?? const {};
    return (
      upCount: (m['up_count'] as num?)?.toInt() ?? 0,
      downCount: (m['down_count'] as num?)?.toInt() ?? 0,
    );
  }

  Future<void> submitReport({
    required int videoId,
    required int episodeId,
    required String sourceCode,
    required String reason,
    String detail = '',
  }) async {
    await _request(
      'POST',
      '/public/reports',
      data: {
        'video_id': videoId,
        'episode_id': episodeId,
        'source_code': sourceCode,
        'reason': reason,
        'detail': detail,
      },
      allowDomainFailover: false,
    );
  }

  // --- Member Auth & Profile ---

  Future<UserProfile> login(String identifier, String password) async {
    final d = await _request(
      'POST',
      '/auth/login',
      data: {'identifier': identifier.trim(), 'password': password},
      allowDomainFailover: false,
    );
    final m = (d as Map<String, dynamic>?) ?? const {};
    final tok = (m['access_token'] ?? '').toString();
    if (tok.isEmpty) throw ApiException('登录未返回有效令牌');
    await storage.setToken(tok);
    return getMe();
  }

  Future<UserProfile> register({
    required String username,
    required String password,
    String email = '',
    String inviteCode = '',
  }) async {
    final d = await _request(
      'POST',
      '/auth/register',
      data: {
        'username': username.trim(),
        'email': email.trim(),
        'password': password,
        'invite_code': inviteCode.trim(),
      },
      allowDomainFailover: false,
    );
    final m = (d as Map<String, dynamic>?) ?? const {};
    final tok = (m['access_token'] ?? '').toString();
    if (tok.isNotEmpty) {
      await storage.setToken(tok);
    }
    return getMe();
  }

  Future<UserProfile> getMe() async {
    final d = await _request('GET', '/me/', allowDomainFailover: false);
    return UserProfile.fromJson((d as Map<String, dynamic>?) ?? const {});
  }

  Future<void> syncHistory({
    required int videoId,
    required int episodeId,
    required int progressSec,
    required int durationSec,
  }) async {
    if (storage.token.isEmpty) return;
    try {
      await _request(
        'PUT',
        '/me/histories',
        data: {
          'video_id': videoId,
          'episode_id': episodeId,
          'progress_sec': progressSec,
          'duration_sec': durationSec,
        },
        allowDomainFailover: false,
      );
    } catch (_) {}
  }

  Future<void> setCloudFavorite(int videoId, bool favorite) async {
    if (storage.token.isEmpty) return;
    try {
      await _request(
        favorite ? 'POST' : 'DELETE',
        '/me/favorites/$videoId',
        allowDomainFailover: false,
      );
    } catch (_) {}
  }

  Future<Map<String, dynamic>> dailyCheckin() async {
    final d = await _request('POST', '/me/checkin', allowDomainFailover: false);
    return (d as Map<String, dynamic>?) ?? const {};
  }

  Future<Map<String, dynamic>> redeemCard(String code) async {
    final d = await _request(
      'POST',
      '/me/redeem',
      data: {'code': code.trim()},
      allowDomainFailover: false,
    );
    return (d as Map<String, dynamic>?) ?? const {};
  }
}
