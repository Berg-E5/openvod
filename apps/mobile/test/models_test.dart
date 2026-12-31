import 'package:flutter_test/flutter_test.dart';
import 'package:openvod_mobile/config/app_config.dart';
import 'package:openvod_mobile/models/models.dart';

void main() {
  test('AppConfig semantic version comparison & URL normalization', () {
    expect(AppConfig.isNewerVersion('2.2.1', '2.2.0'), isTrue);
    expect(AppConfig.isNewerVersion('v3.0.0', '2.9.9'), isTrue);
    expect(AppConfig.isNewerVersion('2.2.0', '2.2.0'), isFalse);
    expect(AppConfig.isNewerVersion('2.1.9', '2.2.0'), isFalse);

    expect(AppConfig.normalizeBaseUrl('lumavod.com/'), 'https://lumavod.com');
    expect(AppConfig.normalizeBaseUrl('https://lumavod.com///'), 'https://lumavod.com');
  });

  test('VideoDetail & PlayManifest JSON parsing matches OpenVOD API contract', () {
    final detail = VideoDetail.fromJson({
      'video': {
        'id': 101,
        'category_id': 2,
        'slug': 'demo-slug',
        'title': '星际穿越',
        'poster_url': '/media/posters/p1.jpg',
        'release_year': 2014,
        'region': '美国',
        'rating': 9.4,
        'remarks': 'HD中字',
        'actors': ['马修·麦康纳', '安妮·海瑟薇'],
      },
      'play_lines': [
        {
          'source': {'id': 3, 'code': 'rym3u8', 'name': '如意极速', 'source_type': 'external_m3u8', 'sort_order': 1},
          'episodes': [
            {'id': 501, 'video_id': 101, 'source_id': 3, 'episode_no': 1, 'title': 'HD正片', 'play_url': 'https://cdn.example.com/a.m3u8'},
          ],
        },
      ],
      'related': [],
    });

    expect(detail.video.title, '星际穿越');
    expect(detail.video.resolvePoster('https://lumavod.com'), 'https://lumavod.com/media/posters/p1.jpg');
    expect(detail.playLines.length, 1);
    expect(detail.playLines.first.source.name, '如意极速');
    expect(detail.playLines.first.episodes.first.id, 501);

    final manifest = PlayManifest.fromJson({
      'video_id': 101,
      'video_title': '星际穿越',
      'video_slug': 'demo-slug',
      'episode_id': 501,
      'episode_title': 'HD正片',
      'source_code': 'rym3u8',
      'source_name': '如意极速',
      'next_episode_id': 502,
      'playback': {
        'mode': 'hls',
        'url': '/api/v1/public/proxy/m3u8?url=test',
        'intro_end_sec': 90,
      },
    });

    expect(manifest.playback.mode, 'hls');
    expect(manifest.playback.resolveStreamUrl('https://lumavod.com'), 'https://lumavod.com/api/v1/public/proxy/m3u8?url=test');
    expect(manifest.nextEpisodeId, 502);
  });
}
