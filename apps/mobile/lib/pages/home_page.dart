import 'package:cached_network_image/cached_network_image.dart';
import 'package:flutter/material.dart';
import '../models/models.dart';
import '../services/api_client.dart';
import '../services/storage_service.dart';
import '../theme/app_theme.dart';
import '../widgets/poster_card.dart';
import 'player_page.dart';
import 'search_page.dart';
import 'video_detail_page.dart';

class HomePage extends StatefulWidget {
  final OpenVodApiClient api;
  final StorageService storage;
  final String appName;
  final String announcement;

  const HomePage({
    super.key,
    required this.api,
    required this.storage,
    required this.appName,
    required this.announcement,
  });

  @override
  State<HomePage> createState() => HomePageState();
}

class HomePageState extends State<HomePage> {
  HomeData? _home;
  List<LocalWatchItem> _recentWatches = const [];
  bool _loading = true;
  String? _error;
  int _heroIdx = 0;

  @override
  void initState() {
    super.initState();
    _load();
  }

  void refreshHistory() {
    if (!mounted) return;
    setState(() => _recentWatches = widget.storage.getRecentWatches());
  }

  Future<void> _load() async {
    setState(() {
      _loading = _home == null;
      _error = null;
      _recentWatches = widget.storage.getRecentWatches();
    });
    try {
      final data = await widget.api.getHome();
      if (!mounted) return;
      setState(() {
        _home = data;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _loading = false;
      });
    }
  }

  void _openVideo(String slug) async {
    await Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => VideoDetailPage(api: widget.api, storage: widget.storage, slug: slug),
      ),
    );
    refreshHistory();
  }

  void _resumeWatch(LocalWatchItem item) async {
    await Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => PlayerPage(
          api: widget.api,
          storage: widget.storage,
          episodeId: item.episodeId,
          videoSlug: item.videoSlug,
          posterUrl: item.posterUrl,
          initialPositionSec: item.progressSec,
        ),
      ),
    );
    refreshHistory();
  }

  String _fmtSec(int sec) {
    final m = sec ~/ 60;
    final s = (sec % 60).toString().padLeft(2, '0');
    return '$m:$s';
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: Row(
          children: [
            Container(
              width: 28,
              height: 28,
              decoration: BoxDecoration(
                color: AppTheme.brand,
                borderRadius: BorderRadius.circular(8),
              ),
              child: Icon(Icons.play_arrow_rounded, color: Colors.white, size: 20),
            ),
            SizedBox(width: 9),
            Text(widget.appName),
          ],
        ),
        actions: [
          IconButton(
            tooltip: '搜索影片',
            icon: Icon(Icons.search_rounded),
            onPressed: () async {
              await Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => SearchPage(api: widget.api, storage: widget.storage),
                ),
              );
              refreshHistory();
            },
          ),
          SizedBox(width: 4),
        ],
      ),
      body: RefreshIndicator(
        color: AppTheme.brand,
        onRefresh: _load,
        child: _buildBody(),
      ),
    );
  }

  Widget _buildBody() {
    if (_loading) {
      return Center(child: CircularProgressIndicator(color: AppTheme.brand));
    }
    if (_error != null && _home == null) {
      return ListView(
        padding: EdgeInsets.all(24),
        children: [
          SizedBox(height: 80),
          Icon(Icons.cloud_off_rounded, size: 52, color: AppTheme.textMuted),
          SizedBox(height: 12),
          Text(_error!, textAlign: TextAlign.center, style: TextStyle(color: AppTheme.textSecondary)),
          SizedBox(height: 16),
          Center(
            child: FilledButton.icon(
              onPressed: _load,
              icon: Icon(Icons.refresh_rounded, size: 18),
              label: Text('重新加载'),
            ),
          ),
        ],
      );
    }

    final home = _home!;
    final baseUrl = widget.api.baseUrl;

    return ListView(
      padding: EdgeInsets.only(bottom: 24),
      children: [
        if (widget.announcement.isNotEmpty)
          Container(
            margin: EdgeInsets.fromLTRB(14, 4, 14, 12),
            padding: EdgeInsets.symmetric(horizontal: 12, vertical: 9),
            decoration: BoxDecoration(
              color: AppTheme.brandSoft,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: AppTheme.brand.withValues(alpha: 0.4)),
            ),
            child: Row(
              children: [
                Icon(Icons.campaign_rounded, size: 17, color: AppTheme.brand),
                SizedBox(width: 8),
                Expanded(
                  child: Text(
                    widget.announcement,
                    style: TextStyle(color: AppTheme.textPrimary, fontSize: 12.5),
                  ),
                ),
              ],
            ),
          ),

        // 1. Hero Featured Carousel
        if (home.featured.isNotEmpty) _buildHeroBanner(home.featured, baseUrl),

        // 2. Guest & Member Continue Watching Strip
        if (_recentWatches.isNotEmpty) _buildContinueWatching(baseUrl),

        // 3. Latest Releases
        if (home.latest.isNotEmpty) ...[
          _sectionHeader('最新上线'),
          _buildVideoGrid(home.latest.take(9).toList(), baseUrl),
        ],

        // 4. Category Sections
        for (final sec in home.sections)
          if (sec.videos.isNotEmpty) ...[
            _sectionHeader(sec.category.name),
            _buildVideoGrid(sec.videos.take(6).toList(), baseUrl),
          ],
      ],
    );
  }

  Widget _buildHeroBanner(List<VideoItem> items, String baseUrl) {
    final slides = items.take(5).toList();
    return Column(
      children: [
        SizedBox(
          height: 205,
          child: PageView.builder(
            itemCount: slides.length,
            onPageChanged: (i) => setState(() => _heroIdx = i),
            itemBuilder: (context, index) {
              final v = slides[index];
              final bg = v.resolveBackdrop(baseUrl);
              return GestureDetector(
                onTap: () => _openVideo(v.slug),
                child: Container(
                  margin: EdgeInsets.symmetric(horizontal: 14, vertical: 6),
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(16),
                    child: Stack(
                      fit: StackFit.expand,
                      children: [
                        if (bg.isNotEmpty)
                          CachedNetworkImage(
                            imageUrl: bg,
                            fit: BoxFit.cover,
                            errorWidget: (_, __, ___) => Container(color: AppTheme.bgElevated),
                          )
                        else
                          Container(color: AppTheme.bgElevated),
                        DecoratedBox(
                          decoration: BoxDecoration(
                            gradient: LinearGradient(
                              begin: Alignment.topCenter,
                              end: Alignment.bottomCenter,
                              colors: [
                                Colors.transparent,
                                Colors.black.withValues(alpha: 0.88),
                              ],
                            ),
                          ),
                        ),
                        Positioned(
                          left: 16,
                          right: 16,
                          bottom: 14,
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Row(
                                children: [
                                  Container(
                                    padding: EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                                    decoration: BoxDecoration(
                                      color: AppTheme.brand,
                                      borderRadius: BorderRadius.circular(6),
                                    ),
                                    child: Text(
                                      v.remarks.isNotEmpty ? v.remarks : '精选推荐',
                                      style: TextStyle(color: Colors.white, fontSize: 10.5, fontWeight: FontWeight.w700),
                                    ),
                                  ),
                                  if (v.rating > 0) ...[
                                    SizedBox(width: 8),
                                    Text(
                                      '★ ${v.rating.toStringAsFixed(1)}',
                                      style: TextStyle(color: AppTheme.accentGold, fontSize: 12, fontWeight: FontWeight.w700),
                                    ),
                                  ],
                                ],
                              ),
                              SizedBox(height: 6),
                              Text(
                                v.title,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(color: Colors.white, fontSize: 18, fontWeight: FontWeight.w800),
                              ),
                              if (v.synopsis.isNotEmpty)
                                Text(
                                  v.synopsis,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(color: Colors.white70, fontSize: 12),
                                ),
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              );
            },
          ),
        ),
        if (slides.length > 1)
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: List.generate(slides.length, (i) {
              final active = i == _heroIdx;
              return AnimatedContainer(
                duration: Duration(milliseconds: 200),
                margin: EdgeInsets.symmetric(horizontal: 3, vertical: 4),
                width: active ? 18 : 6,
                height: 6,
                decoration: BoxDecoration(
                  color: active ? AppTheme.brand : AppTheme.borderSubtle,
                  borderRadius: BorderRadius.circular(999),
                ),
              );
            }),
          ),
      ],
    );
  }

  Widget _buildContinueWatching(String baseUrl) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: EdgeInsets.fromLTRB(14, 14, 14, 8),
          child: Row(
            children: [
              Text('继续观看', style: TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
              Spacer(),
              TextButton(
                onPressed: () async {
                  await widget.storage.clearRecentWatches();
                  refreshHistory();
                },
                style: TextButton.styleFrom(visualDensity: VisualDensity.compact),
                child: Text('清空', style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
              ),
            ],
          ),
        ),
        SizedBox(
          height: 158,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            padding: EdgeInsets.symmetric(horizontal: 14),
            itemCount: _recentWatches.take(10).length,
            separatorBuilder: (_, __) => SizedBox(width: 10),
            itemBuilder: (context, idx) {
              final w = _recentWatches[idx];
              final imgUrl = w.posterUrl.startsWith('http')
                  ? w.posterUrl
                  : (w.posterUrl.isNotEmpty ? '$baseUrl${w.posterUrl}' : '');
              return GestureDetector(
                onTap: () => _resumeWatch(w),
                child: SizedBox(
                  width: 118,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: ClipRRect(
                          borderRadius: BorderRadius.circular(10),
                          child: Stack(
                            fit: StackFit.expand,
                            children: [
                              if (imgUrl.isNotEmpty)
                                CachedNetworkImage(
                                  imageUrl: imgUrl,
                                  fit: BoxFit.cover,
                                  errorWidget: (_, __, ___) => Container(color: AppTheme.bgElevated),
                                )
                              else
                                Container(color: AppTheme.bgElevated),
                              Center(
                                child: Container(
                                  padding: EdgeInsets.all(6),
                                  decoration: BoxDecoration(
                                    color: Colors.black54,
                                    shape: BoxShape.circle,
                                  ),
                                  child: Icon(Icons.play_arrow_rounded, color: Colors.white, size: 22),
                                ),
                              ),
                              Positioned(
                                left: 0,
                                right: 0,
                                bottom: 0,
                                child: LinearProgressIndicator(
                                  value: w.progressRatio > 0 ? w.progressRatio : 0.12,
                                  minHeight: 3.5,
                                  backgroundColor: Colors.black54,
                                  valueColor: AlwaysStoppedAnimation<Color>(AppTheme.brand),
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                      SizedBox(height: 5),
                      Text(
                        w.title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600),
                      ),
                      Text(
                        w.progressSec >= 10
                            ? '${w.episodeTitle} · ${_fmtSec(w.progressSec)}'
                            : w.episodeTitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: AppTheme.textMuted, fontSize: 11),
                      ),
                    ],
                  ),
                ),
              );
            },
          ),
        ),
      ],
    );
  }

  Widget _sectionHeader(String title) {
    return Padding(
      padding: EdgeInsets.fromLTRB(14, 18, 14, 10),
      child: Row(
        children: [
          Container(
            width: 3.5,
            height: 16,
            decoration: BoxDecoration(
              color: AppTheme.brand,
              borderRadius: BorderRadius.circular(4),
            ),
          ),
          SizedBox(width: 8),
          Text(title, style: TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
        ],
      ),
    );
  }

  Widget _buildVideoGrid(List<VideoItem> videos, String baseUrl) {
    return GridView.builder(
      shrinkWrap: true,
      physics: NeverScrollableScrollPhysics(),
      padding: EdgeInsets.symmetric(horizontal: 14),
      itemCount: videos.length,
      gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
        crossAxisCount: 3,
        mainAxisSpacing: 14,
        crossAxisSpacing: 10,
        childAspectRatio: 0.57,
      ),
      itemBuilder: (_, idx) => PosterCard(
        video: videos[idx],
        baseUrl: baseUrl,
        onTap: () => _openVideo(videos[idx].slug),
      ),
    );
  }
}
