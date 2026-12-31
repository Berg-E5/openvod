import 'package:cached_network_image/cached_network_image.dart';
import 'package:flutter/material.dart';
import '../models/models.dart';
import '../services/api_client.dart';
import '../services/storage_service.dart';
import '../theme/app_theme.dart';
import '../widgets/poster_card.dart';
import 'player_page.dart';

class VideoDetailPage extends StatefulWidget {
  final OpenVodApiClient api;
  final StorageService storage;
  final String slug;

  const VideoDetailPage({
    super.key,
    required this.api,
    required this.storage,
    required this.slug,
  });

  @override
  State<VideoDetailPage> createState() => _VideoDetailPageState();
}

class _VideoDetailPageState extends State<VideoDetailPage> {
  VideoDetail? _detail;
  List<CommentItem> _comments = const [];
  LocalWatchItem? _lastWatch;
  bool _isFav = false;
  bool _loading = true;
  String? _error;

  int _selectedLineIdx = 0;
  bool _reverseEps = false;
  String _epFilter = '';
  int _upCount = 0;
  int _downCount = 0;
  final TextEditingController _cmtCtrl = TextEditingController();

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _cmtCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final d = await widget.api.getVideoDetail(widget.slug);
      final cmts = await widget.api.listComments(d.video.id);
      if (!mounted) return;
      setState(() {
        _detail = d;
        _comments = cmts;
        _upCount = d.video.upCount;
        _downCount = d.video.downCount;
        _lastWatch = widget.storage.findWatchByVideoId(d.video.id);
        _isFav = widget.storage.isLocalFavorite(d.video.id);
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

  Future<void> _playEpisode(int epId, {int startSec = 0}) async {
    final detail = _detail;
    if (detail == null) return;
    await Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => PlayerPage(
          api: widget.api,
          storage: widget.storage,
          episodeId: epId,
          videoSlug: detail.video.slug,
          posterUrl: detail.video.resolvePoster(widget.api.baseUrl),
          initialPositionSec: startSec,
          preloadedDetail: detail,
        ),
      ),
    );
    if (mounted) {
      setState(() => _lastWatch = widget.storage.findWatchByVideoId(detail.video.id));
    }
  }

  Future<void> _toggleFavorite() async {
    final v = _detail?.video;
    if (v == null) return;
    final next = await widget.storage.toggleLocalFavorite(
      LocalFavItem(
        videoId: v.id,
        slug: v.slug,
        title: v.title,
        posterUrl: v.resolvePoster(widget.api.baseUrl),
        remarks: v.remarks,
      ),
    );
    await widget.api.setCloudFavorite(v.id, next);
    if (!mounted) return;
    setState(() => _isFav = next);
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(next ? '已加入追剧收藏' : '已取消收藏')),
    );
  }

  Future<void> _vote(String dir) async {
    final v = _detail?.video;
    if (v == null) return;
    try {
      final res = await widget.api.voteVideo(v.id, dir);
      if (mounted) {
        setState(() {
          _upCount = res.upCount;
          _downCount = res.downCount;
        });
      }
    } catch (_) {}
  }

  Future<void> _submitComment() async {
    final v = _detail?.video;
    final txt = _cmtCtrl.text.trim();
    if (v == null || txt.isEmpty) return;
    try {
      await widget.api.postComment(videoId: v.id, content: txt);
      _cmtCtrl.clear();
      FocusScope.of(context).unfocus();
      final cmts = await widget.api.listComments(v.id);
      if (mounted) {
        setState(() => _comments = cmts);
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('影评发表成功')));
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.toString())));
      }
    }
  }

  String _fmtSec(int sec) => '${sec ~/ 60}:${(sec % 60).toString().padLeft(2, '0')}';

  @override
  Widget build(BuildContext context) {
    if (_loading) {
      return Scaffold(
        appBar: AppBar(),
        body: Center(child: CircularProgressIndicator(color: AppTheme.brand)),
      );
    }
    if (_error != null || _detail == null) {
      return Scaffold(
        appBar: AppBar(),
        body: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(_error ?? '影片不存在'),
              SizedBox(height: 12),
              FilledButton(onPressed: _load, child: Text('重试')),
            ],
          ),
        ),
      );
    }

    final detail = _detail!;
    final v = detail.video;
    final baseUrl = widget.api.baseUrl;
    final poster = v.resolvePoster(baseUrl);
    final lines = detail.playLines;
    final activeLine = lines.isNotEmpty ? lines[_selectedLineIdx.clamp(0, lines.length - 1)] : null;
    final allEps = activeLine?.episodes ?? const <EpisodeModel>[];
    final orderedEps = _reverseEps ? allEps.reversed.toList() : allEps;
    final filteredEps = _epFilter.trim().isEmpty
        ? orderedEps
        : orderedEps.where((e) => e.title.toLowerCase().contains(_epFilter.trim().toLowerCase())).toList();

    final firstEpId = lines.isNotEmpty && lines.first.episodes.isNotEmpty ? lines.first.episodes.first.id : 0;
    final resumeEpId = _lastWatch?.episodeId ?? firstEpId;
    final resumeLabel = _lastWatch != null
        ? '继续观看 · ${_lastWatch!.episodeTitle}${_lastWatch!.progressSec >= 10 ? ' (${_fmtSec(_lastWatch!.progressSec)})' : ''}'
        : '立即播放';

    return Scaffold(
      appBar: AppBar(title: Text(v.title, maxLines: 1, overflow: TextOverflow.ellipsis)),
      body: ListView(
        padding: EdgeInsets.only(bottom: 32),
        children: [
          // Header Card
          Container(
            margin: EdgeInsets.fromLTRB(14, 6, 14, 14),
            padding: EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: AppTheme.bgSurface,
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: AppTheme.borderSubtle),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    ClipRRect(
                      borderRadius: BorderRadius.circular(10),
                      child: SizedBox(
                        width: 108,
                        height: 152,
                        child: poster.isNotEmpty
                            ? CachedNetworkImage(
                                imageUrl: poster,
                                fit: BoxFit.cover,
                                errorWidget: (_, __, ___) => Container(color: AppTheme.bgElevated),
                              )
                            : Container(color: AppTheme.bgElevated),
                      ),
                    ),
                    SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(v.title, style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800)),
                          SizedBox(height: 6),
                          Wrap(
                            spacing: 6,
                            runSpacing: 4,
                            children: [
                              if (v.rating > 0)
                                _metaPill('★ ${v.rating.toStringAsFixed(1)}', AppTheme.accentGold),
                              if (v.releaseYear > 0) _metaPill('${v.releaseYear}', AppTheme.textSecondary),
                              if (v.region.isNotEmpty) _metaPill(v.region, AppTheme.textSecondary),
                              if (v.remarks.isNotEmpty) _metaPill(v.remarks, AppTheme.brand),
                            ],
                          ),
                          if (v.directors.isNotEmpty) ...[
                            SizedBox(height: 8),
                            Text('导演：${v.directors.join(' / ')}', maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                          ],
                          if (v.actors.isNotEmpty) ...[
                            SizedBox(height: 4),
                            Text('主演：${v.actors.join(' / ')}', maxLines: 2, overflow: TextOverflow.ellipsis, style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                          ],
                        ],
                      ),
                    ),
                  ],
                ),
                if (v.synopsis.isNotEmpty) ...[
                  SizedBox(height: 12),
                  Text(v.synopsis, maxLines: 4, overflow: TextOverflow.ellipsis, style: TextStyle(color: AppTheme.textSecondary, fontSize: 13, height: 1.5)),
                ],
                SizedBox(height: 14),
                Row(
                  children: [
                    Expanded(
                      child: FilledButton.icon(
                        style: FilledButton.styleFrom(
                          backgroundColor: AppTheme.brand,
                          padding: EdgeInsets.symmetric(vertical: 12),
                          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                        ),
                        onPressed: resumeEpId > 0
                            ? () => _playEpisode(resumeEpId, startSec: _lastWatch?.progressSec ?? 0)
                            : null,
                        icon: Icon(Icons.play_arrow_rounded),
                        label: Text(resumeLabel, maxLines: 1, overflow: TextOverflow.ellipsis),
                      ),
                    ),
                    SizedBox(width: 8),
                    IconButton.filledTonal(
                      onPressed: _toggleFavorite,
                      icon: Icon(_isFav ? Icons.bookmark_rounded : Icons.bookmark_border_rounded, color: _isFav ? AppTheme.brand : null),
                      tooltip: '收藏追剧',
                    ),
                    IconButton.filledTonal(
                      onPressed: () => _vote('up'),
                      icon: Icon(Icons.thumb_up_alt_outlined, size: 18),
                      tooltip: '顶 ($_upCount)',
                    ),
                    IconButton.filledTonal(
                      onPressed: () => _vote('down'),
                      icon: Icon(Icons.thumb_down_alt_outlined, size: 18),
                      tooltip: '踩 ($_downCount)',
                    ),
                  ],
                ),
              ],
            ),
          ),

          // Play Lines & Episodes
          if (lines.isNotEmpty) ...[
            Padding(
              padding: EdgeInsets.fromLTRB(14, 4, 14, 8),
              child: Row(
                children: [
                  Text('播放线路与选集', style: TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
                  Spacer(),
                  TextButton.icon(
                    onPressed: () => setState(() => _reverseEps = !_reverseEps),
                    icon: Icon(_reverseEps ? Icons.arrow_upward_rounded : Icons.arrow_downward_rounded, size: 15),
                    label: Text(_reverseEps ? '正序' : '倒序', style: TextStyle(fontSize: 12.5)),
                  ),
                ],
              ),
            ),
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              padding: EdgeInsets.symmetric(horizontal: 14),
              child: Row(
                children: List.generate(lines.length, (i) {
                  final line = lines[i];
                  return Padding(
                    padding: EdgeInsets.only(right: 8),
                    child: ChoiceChip(
                      label: Text('${line.source.name} (${line.episodes.length})'),
                      selected: _selectedLineIdx == i,
                      onSelected: (_) => setState(() {
                        _selectedLineIdx = i;
                        _epFilter = '';
                      }),
                    ),
                  );
                }),
              ),
            ),
            if (allEps.length > 24)
              Padding(
                padding: EdgeInsets.fromLTRB(14, 10, 14, 2),
                child: TextField(
                  decoration: InputDecoration(
                    hintText: '输入集数快速定位（如 15）',
                    prefixIcon: Icon(Icons.filter_list_rounded, size: 18),
                    isDense: true,
                  ),
                  onChanged: (val) => setState(() => _epFilter = val),
                ),
              ),
            SizedBox(height: 10),
            Padding(
              padding: EdgeInsets.symmetric(horizontal: 14),
              child: Wrap(
                spacing: 8,
                runSpacing: 8,
                children: filteredEps.map((ep) {
                  final watched = _lastWatch?.episodeId == ep.id;
                  return InkWell(
                    borderRadius: BorderRadius.circular(9),
                    onTap: () => _playEpisode(ep.id, startSec: watched ? (_lastWatch?.progressSec ?? 0) : 0),
                    child: Container(
                      constraints: BoxConstraints(minWidth: 74),
                      padding: EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                      decoration: BoxDecoration(
                        color: watched ? AppTheme.brandSoft : AppTheme.bgElevated,
                        borderRadius: BorderRadius.circular(9),
                        border: Border.all(color: watched ? AppTheme.brand : AppTheme.borderSubtle),
                      ),
                      child: Text(
                        ep.title,
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          color: watched ? AppTheme.brand : AppTheme.textPrimary,
                          fontSize: 12.5,
                          fontWeight: watched ? FontWeight.w700 : FontWeight.w500,
                        ),
                      ),
                    ),
                  );
                }).toList(),
              ),
            ),
          ],

          // Related Recommendations
          if (detail.related.isNotEmpty) ...[
            Padding(
              padding: EdgeInsets.fromLTRB(14, 22, 14, 10),
              child: Text('相关推荐', style: TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
            ),
            GridView.builder(
              shrinkWrap: true,
              physics: NeverScrollableScrollPhysics(),
              padding: EdgeInsets.symmetric(horizontal: 14),
              itemCount: detail.related.take(6).length,
              gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
                crossAxisCount: 3,
                mainAxisSpacing: 14,
                crossAxisSpacing: 10,
                childAspectRatio: 0.57,
              ),
              itemBuilder: (_, idx) => PosterCard(
                video: detail.related[idx],
                baseUrl: baseUrl,
                onTap: () => Navigator.of(context).pushReplacement(
                  MaterialPageRoute(
                    builder: (_) => VideoDetailPage(api: widget.api, storage: widget.storage, slug: detail.related[idx].slug),
                  ),
                ),
              ),
            ),
          ],

          // Comments Section
          Padding(
            padding: EdgeInsets.fromLTRB(14, 22, 14, 8),
            child: Text('影评讨论 (${_comments.length})', style: TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
          ),
          Padding(
            padding: EdgeInsets.symmetric(horizontal: 14),
            child: Row(
              children: [
                Expanded(
                  child: TextField(
                    controller: _cmtCtrl,
                    decoration: InputDecoration(hintText: '写下你的观影感受...', isDense: true),
                  ),
                ),
                SizedBox(width: 8),
                FilledButton(onPressed: _submitComment, child: Text('发送')),
              ],
            ),
          ),
          SizedBox(height: 10),
          if (_comments.isEmpty)
            Padding(
              padding: EdgeInsets.symmetric(vertical: 16),
              child: Center(child: Text('暂无影评，来抢沙发吧！', style: TextStyle(color: AppTheme.textMuted, fontSize: 13))),
            )
          else
            ..._comments.take(15).map(
              (c) => Container(
                margin: EdgeInsets.fromLTRB(14, 0, 14, 8),
                padding: EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: AppTheme.bgSurface,
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: AppTheme.borderSubtle),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Text(c.authorName, style: TextStyle(fontWeight: FontWeight.w700, fontSize: 13)),
                        if (c.rating > 0) ...[
                          SizedBox(width: 8),
                          Text('${c.rating} 分', style: TextStyle(color: AppTheme.accentGold, fontSize: 12)),
                        ],
                      ],
                    ),
                    SizedBox(height: 4),
                    Text(c.content, style: TextStyle(color: AppTheme.textSecondary, fontSize: 13)),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }

  Widget _metaPill(String text, Color color) {
    return Container(
      padding: EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(
        color: AppTheme.bgElevated,
        borderRadius: BorderRadius.circular(6),
      ),
      child: Text(text, style: TextStyle(color: color, fontSize: 11.5, fontWeight: FontWeight.w600)),
    );
  }
}
