int _asInt(dynamic v, [int fallback = 0]) {
  if (v is int) return v;
  if (v is num) return v.toInt();
  if (v is String) return int.tryParse(v.trim()) ?? fallback;
  return fallback;
}

double _asDouble(dynamic v, [double fallback = 0.0]) {
  if (v is double) return v;
  if (v is num) return v.toDouble();
  if (v is String) return double.tryParse(v.trim()) ?? fallback;
  return fallback;
}

String _asString(dynamic v, [String fallback = '']) {
  if (v == null) return fallback;
  return v.toString();
}

List<String> _asStringList(dynamic v) {
  if (v is List) {
    return v.map((e) => e.toString().trim()).where((e) => e.isNotEmpty).toList();
  }
  return const [];
}

class CategoryModel {
  final int id;
  final int parentId;
  final String name;
  final String slug;

  const CategoryModel({
    required this.id,
    required this.parentId,
    required this.name,
    required this.slug,
  });

  factory CategoryModel.fromJson(Map<String, dynamic> j) => CategoryModel(
        id: _asInt(j['id']),
        parentId: _asInt(j['parent_id']),
        name: _asString(j['name']),
        slug: _asString(j['slug']),
      );
}

class VideoItem {
  final int id;
  final int categoryId;
  final String slug;
  final String title;
  final String subTitle;
  final String posterUrl;
  final String backdropUrl;
  final String synopsis;
  final int releaseYear;
  final String region;
  final String language;
  final List<String> directors;
  final List<String> actors;
  final List<String> genres;
  final String remarks;
  final double rating;
  final int hitsTotal;
  final int upCount;
  final int downCount;

  const VideoItem({
    required this.id,
    required this.categoryId,
    required this.slug,
    required this.title,
    required this.subTitle,
    required this.posterUrl,
    required this.backdropUrl,
    required this.synopsis,
    required this.releaseYear,
    required this.region,
    required this.language,
    required this.directors,
    required this.actors,
    required this.genres,
    required this.remarks,
    required this.rating,
    required this.hitsTotal,
    required this.upCount,
    required this.downCount,
  });

  factory VideoItem.fromJson(Map<String, dynamic> j) => VideoItem(
        id: _asInt(j['id']),
        categoryId: _asInt(j['category_id']),
        slug: _asString(j['slug']),
        title: _asString(j['title']),
        subTitle: _asString(j['sub_title']),
        posterUrl: _asString(j['poster_url']),
        backdropUrl: _asString(j['backdrop_url']),
        synopsis: _asString(j['synopsis']),
        releaseYear: _asInt(j['release_year']),
        region: _asString(j['region']),
        language: _asString(j['language']),
        directors: _asStringList(j['directors']),
        actors: _asStringList(j['actors']),
        genres: _asStringList(j['genres']),
        remarks: _asString(j['remarks']),
        rating: _asDouble(j['rating']),
        hitsTotal: _asInt(j['hits_total']),
        upCount: _asInt(j['up_count']),
        downCount: _asInt(j['down_count']),
      );

  String resolvePoster(String baseUrl) {
    if (posterUrl.isEmpty) return '';
    if (posterUrl.startsWith('http://') || posterUrl.startsWith('https://')) {
      return posterUrl;
    }
    return '$baseUrl${posterUrl.startsWith('/') ? '' : '/'}$posterUrl';
  }

  String resolveBackdrop(String baseUrl) {
    final raw = backdropUrl.isNotEmpty ? backdropUrl : posterUrl;
    if (raw.isEmpty) return '';
    if (raw.startsWith('http://') || raw.startsWith('https://')) return raw;
    return '$baseUrl${raw.startsWith('/') ? '' : '/'}$raw';
  }
}

class CategorySection {
  final CategoryModel category;
  final List<VideoItem> videos;

  const CategorySection({required this.category, required this.videos});

  factory CategorySection.fromJson(Map<String, dynamic> j) => CategorySection(
        category: CategoryModel.fromJson((j['category'] as Map<String, dynamic>?) ?? const {}),
        videos: ((j['videos'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(VideoItem.fromJson)
            .toList(),
      );
}

class HomeData {
  final List<VideoItem> featured;
  final List<VideoItem> latest;
  final List<VideoItem> hot;
  final List<CategorySection> sections;

  const HomeData({
    required this.featured,
    required this.latest,
    required this.hot,
    required this.sections,
  });

  factory HomeData.fromJson(Map<String, dynamic> j) => HomeData(
        featured: ((j['featured'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(VideoItem.fromJson)
            .toList(),
        latest: ((j['latest'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(VideoItem.fromJson)
            .toList(),
        hot: ((j['hot'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(VideoItem.fromJson)
            .toList(),
        sections: ((j['sections'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(CategorySection.fromJson)
            .toList(),
      );
}

class PlaySourceModel {
  final int id;
  final String code;
  final String name;
  final String sourceType;
  final int sortOrder;

  const PlaySourceModel({
    required this.id,
    required this.code,
    required this.name,
    required this.sourceType,
    required this.sortOrder,
  });

  factory PlaySourceModel.fromJson(Map<String, dynamic> j) => PlaySourceModel(
        id: _asInt(j['id']),
        code: _asString(j['code']),
        name: _asString(j['name'], _asString(j['code'])),
        sourceType: _asString(j['source_type']),
        sortOrder: _asInt(j['sort_order']),
      );
}

class EpisodeModel {
  final int id;
  final int videoId;
  final int sourceId;
  final int episodeNo;
  final String title;
  final String playUrl;
  final bool isVip;

  const EpisodeModel({
    required this.id,
    required this.videoId,
    required this.sourceId,
    required this.episodeNo,
    required this.title,
    required this.playUrl,
    required this.isVip,
  });

  factory EpisodeModel.fromJson(Map<String, dynamic> j) => EpisodeModel(
        id: _asInt(j['id']),
        videoId: _asInt(j['video_id']),
        sourceId: _asInt(j['source_id']),
        episodeNo: _asInt(j['episode_no'], 1),
        title: _asString(j['title'], '正片'),
        playUrl: _asString(j['play_url']),
        isVip: j['is_vip'] == true,
      );
}

class PlayLineGroup {
  final PlaySourceModel source;
  final List<EpisodeModel> episodes;

  const PlayLineGroup({required this.source, required this.episodes});

  factory PlayLineGroup.fromJson(Map<String, dynamic> j) => PlayLineGroup(
        source: PlaySourceModel.fromJson((j['source'] as Map<String, dynamic>?) ?? const {}),
        episodes: ((j['episodes'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(EpisodeModel.fromJson)
            .toList(),
      );
}

class VideoDetail {
  final VideoItem video;
  final List<PlayLineGroup> playLines;
  final List<VideoItem> related;

  const VideoDetail({
    required this.video,
    required this.playLines,
    required this.related,
  });

  factory VideoDetail.fromJson(Map<String, dynamic> j) => VideoDetail(
        video: VideoItem.fromJson((j['video'] as Map<String, dynamic>?) ?? const {}),
        playLines: ((j['play_lines'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(PlayLineGroup.fromJson)
            .toList(),
        related: ((j['related'] as List?) ?? const [])
            .whereType<Map<String, dynamic>>()
            .map(VideoItem.fromJson)
            .toList(),
      );
}

class PlaybackInfo {
  final String mode; // hls | mp4 | iframe
  final String url;
  final String iframeUrl;
  final List<String> fallbackParsers;
  final String playTip;
  final bool previewOnly;
  final int previewSec;
  final int introEndSec;
  final int outroStartSec;

  const PlaybackInfo({
    required this.mode,
    required this.url,
    required this.iframeUrl,
    required this.fallbackParsers,
    required this.playTip,
    required this.previewOnly,
    required this.previewSec,
    required this.introEndSec,
    required this.outroStartSec,
  });

  factory PlaybackInfo.fromJson(Map<String, dynamic> j) => PlaybackInfo(
        mode: _asString(j['mode'], 'hls'),
        url: _asString(j['url']),
        iframeUrl: _asString(j['iframe_url']),
        fallbackParsers: _asStringList(j['fallback_parsers']),
        playTip: _asString(j['play_tip']),
        previewOnly: j['preview_only'] == true,
        previewSec: _asInt(j['preview_sec']),
        introEndSec: _asInt(j['intro_end_sec']),
        outroStartSec: _asInt(j['outro_start_sec']),
      );

  String resolveStreamUrl(String baseUrl) {
    final target = mode == 'iframe' ? iframeUrl : url;
    if (target.isEmpty) return '';
    if (target.startsWith('http://') || target.startsWith('https://')) {
      return target;
    }
    return '$baseUrl${target.startsWith('/') ? '' : '/'}$target';
  }
}

class PlayManifest {
  final int videoId;
  final String videoTitle;
  final String videoSlug;
  final int episodeId;
  final String episodeTitle;
  final String sourceCode;
  final String sourceName;
  final PlaybackInfo playback;
  final int nextEpisodeId;

  const PlayManifest({
    required this.videoId,
    required this.videoTitle,
    required this.videoSlug,
    required this.episodeId,
    required this.episodeTitle,
    required this.sourceCode,
    required this.sourceName,
    required this.playback,
    required this.nextEpisodeId,
  });

  factory PlayManifest.fromJson(Map<String, dynamic> j) => PlayManifest(
        videoId: _asInt(j['video_id']),
        videoTitle: _asString(j['video_title']),
        videoSlug: _asString(j['video_slug']),
        episodeId: _asInt(j['episode_id']),
        episodeTitle: _asString(j['episode_title']),
        sourceCode: _asString(j['source_code']),
        sourceName: _asString(j['source_name'], _asString(j['source_code'])),
        playback: PlaybackInfo.fromJson((j['playback'] as Map<String, dynamic>?) ?? const {}),
        nextEpisodeId: _asInt(j['next_episode_id']),
      );
}

class DanmakuItem {
  final int id;
  final double timeOffset;
  final String color;
  final String content;

  const DanmakuItem({
    required this.id,
    required this.timeOffset,
    required this.color,
    required this.content,
  });

  factory DanmakuItem.fromJson(Map<String, dynamic> j) => DanmakuItem(
        id: _asInt(j['id']),
        timeOffset: _asDouble(j['time_offset']),
        color: _asString(j['color'], '#FFFFFF'),
        content: _asString(j['content']),
      );
}

class CommentItem {
  final int id;
  final String authorName;
  final String content;
  final int rating;
  final String createdAt;

  const CommentItem({
    required this.id,
    required this.authorName,
    required this.content,
    required this.rating,
    required this.createdAt,
  });

  factory CommentItem.fromJson(Map<String, dynamic> j) => CommentItem(
        id: _asInt(j['id']),
        authorName: _asString(j['author_name'], '影迷'),
        content: _asString(j['content']),
        rating: _asInt(j['rating']),
        createdAt: _asString(j['created_at']),
      );
}

class AppRemoteConfig {
  final String appName;
  final String latestVersion;
  final String minVersion;
  final bool forceUpdate;
  final String androidDownloadUrl;
  final String iosDownloadUrl;
  final String releaseNotes;
  final List<String> backupDomains;
  final String announcement;

  const AppRemoteConfig({
    required this.appName,
    required this.latestVersion,
    required this.minVersion,
    required this.forceUpdate,
    required this.androidDownloadUrl,
    required this.iosDownloadUrl,
    required this.releaseNotes,
    required this.backupDomains,
    required this.announcement,
  });

  factory AppRemoteConfig.fromJson(Map<String, dynamic> j) => AppRemoteConfig(
        appName: _asString(j['app_name'], '光影点播'),
        latestVersion: _asString(j['latest_version'], '2.2.0'),
        minVersion: _asString(j['min_version'], '1.0.0'),
        forceUpdate: j['force_update'] == true,
        androidDownloadUrl: _asString(j['android_download_url']),
        iosDownloadUrl: _asString(j['ios_download_url']),
        releaseNotes: _asString(j['release_notes']),
        backupDomains: _asStringList(j['backup_domains']),
        announcement: _asString(j['announcement']),
      );
}

class UserProfile {
  final int id;
  final String username;
  final String email;
  final String nickname;
  final String role;
  final int vipLevel;
  final String vipExpireAt;
  final int points;
  final String inviteCode;
  final String groupName;

  const UserProfile({
    required this.id,
    required this.username,
    required this.email,
    required this.nickname,
    required this.role,
    required this.vipLevel,
    required this.vipExpireAt,
    required this.points,
    required this.inviteCode,
    required this.groupName,
  });

  factory UserProfile.fromJson(Map<String, dynamic> j) {
    final grp = j['group'] as Map<String, dynamic>?;
    return UserProfile(
      id: _asInt(j['id']),
      username: _asString(j['username']),
      email: _asString(j['email']),
      nickname: _asString(j['nickname'], _asString(j['username'])),
      role: _asString(j['role'], 'member'),
      vipLevel: _asInt(j['vip_level']),
      vipExpireAt: _asString(j['vip_expire_at']),
      points: _asInt(j['points']),
      inviteCode: _asString(j['invite_code']),
      groupName: _asString(grp?['name'], '普通会员'),
    );
  }
}

class LocalWatchItem {
  final int videoId;
  final String videoSlug;
  final String title;
  final String posterUrl;
  final int episodeId;
  final String episodeTitle;
  final String sourceName;
  final int progressSec;
  final int durationSec;
  final int updatedAtMs;

  const LocalWatchItem({
    required this.videoId,
    required this.videoSlug,
    required this.title,
    required this.posterUrl,
    required this.episodeId,
    required this.episodeTitle,
    required this.sourceName,
    required this.progressSec,
    required this.durationSec,
    required this.updatedAtMs,
  });

  Map<String, dynamic> toJson() => {
        'video_id': videoId,
        'video_slug': videoSlug,
        'title': title,
        'poster_url': posterUrl,
        'episode_id': episodeId,
        'episode_title': episodeTitle,
        'source_name': sourceName,
        'progress_sec': progressSec,
        'duration_sec': durationSec,
        'updated_at_ms': updatedAtMs,
      };

  factory LocalWatchItem.fromJson(Map<String, dynamic> j) => LocalWatchItem(
        videoId: _asInt(j['video_id']),
        videoSlug: _asString(j['video_slug']),
        title: _asString(j['title']),
        posterUrl: _asString(j['poster_url']),
        episodeId: _asInt(j['episode_id']),
        episodeTitle: _asString(j['episode_title']),
        sourceName: _asString(j['source_name']),
        progressSec: _asInt(j['progress_sec']),
        durationSec: _asInt(j['duration_sec']),
        updatedAtMs: _asInt(j['updated_at_ms']),
      );

  double get progressRatio {
    if (durationSec <= 0 || progressSec <= 0) return 0.0;
    final r = progressSec / durationSec;
    return r.clamp(0.03, 1.0);
  }
}

class LocalFavItem {
  final int videoId;
  final String slug;
  final String title;
  final String posterUrl;
  final String remarks;

  const LocalFavItem({
    required this.videoId,
    required this.slug,
    required this.title,
    required this.posterUrl,
    required this.remarks,
  });

  Map<String, dynamic> toJson() => {
        'video_id': videoId,
        'slug': slug,
        'title': title,
        'poster_url': posterUrl,
        'remarks': remarks,
      };

  factory LocalFavItem.fromJson(Map<String, dynamic> j) => LocalFavItem(
        videoId: _asInt(j['video_id']),
        slug: _asString(j['slug']),
        title: _asString(j['title']),
        posterUrl: _asString(j['poster_url']),
        remarks: _asString(j['remarks']),
      );
}
