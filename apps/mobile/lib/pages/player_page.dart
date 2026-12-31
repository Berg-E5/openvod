import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../models/models.dart';
import '../services/api_client.dart';
import '../services/storage_service.dart';
import '../theme/app_theme.dart';
import '../widgets/cinema_player.dart';

class PlayerPage extends StatefulWidget {
  final OpenVodApiClient api;
  final StorageService storage;
  final int episodeId;
  final String videoSlug;
  final String posterUrl;
  final int initialPositionSec;
  final VideoDetail? preloadedDetail;

  const PlayerPage({
    super.key,
    required this.api,
    required this.storage,
    required this.episodeId,
    required this.videoSlug,
    this.posterUrl = '',
    this.initialPositionSec = 0,
    this.preloadedDetail,
  });

  @override
  State<PlayerPage> createState() => _PlayerPageState();
}

class _PlayerPageState extends State<PlayerPage> {
  final GlobalKey<CinemaVideoPlayerState> _playerKey = GlobalKey();
  final TextEditingController _dmCtrl = TextEditingController();

  PlayManifest? _manifest;
  VideoDetail? _detail;
  List<DanmakuItem> _danmaku = const [];
  late int _currentEpisodeId;
  late int _startPosSec;
  int _selectedLineIdx = 0;
  bool _loading = true;
  String? _error;
  bool _isFullscreen = false;
  bool _danmakuEnabled = true;
  String _posterUrl = '';

  final Set<int> _triedFailoverEpisodes = {};

  @override
  void initState() {
    super.initState();
    _currentEpisodeId = widget.episodeId;
    _startPosSec = widget.initialPositionSec;
    _detail = widget.preloadedDetail;
    _posterUrl = widget.posterUrl;
    _danmakuEnabled = widget.storage.danmakuEnabled;
    _loadEpisode(_currentEpisodeId);
  }

  @override
  void dispose() {
    _dmCtrl.dispose();
    if (_isFullscreen) {
      _restorePortraitSystemUI();
    }
    super.dispose();
  }

  void _restorePortraitSystemUI() {
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    SystemChrome.setPreferredOrientations([
      DeviceOrientation.portraitUp,
      DeviceOrientation.portraitDown,
    ]);
  }

  Future<void> _setFullscreen(bool full) async {
    if (_isFullscreen == full) return;
    setState(() => _isFullscreen = full);
    if (full) {
      await SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
      await SystemChrome.setPreferredOrientations([
        DeviceOrientation.landscapeLeft,
        DeviceOrientation.landscapeRight,
      ]);
    } else {
      _restorePortraitSystemUI();
    }
  }

  Future<void> _loadEpisode(int epId, {int startSec = -1}) async {
    setState(() {
      _loading = true;
      _error = null;
      _currentEpisodeId = epId;
      if (startSec >= 0) _startPosSec = startSec;
    });

    try {
      final manifest = await widget.api.resolvePlayback(epId);
      final dmList = await widget.api.listDanmaku(epId);
      VideoDetail? detail = _detail;
      if (detail == null || detail.video.slug != manifest.videoSlug) {
        try {
          detail = await widget.api.getVideoDetail(
            manifest.videoSlug.isNotEmpty ? manifest.videoSlug : widget.videoSlug,
          );
        } catch (_) {}
      }

      if (!mounted) return;
      final resolvedPoster = _posterUrl.isNotEmpty
          ? _posterUrl
          : (detail?.video.resolvePoster(widget.api.baseUrl) ?? '');

      var lineIdx = 0;
      if (detail != null) {
        for (var i = 0; i < detail.playLines.length; i++) {
          if (detail.playLines[i].source.code == manifest.sourceCode) {
            lineIdx = i;
            break;
          }
        }
      }

      // Immediately persist initial watch record so Continue Watching reflects latest episode
      await widget.storage.saveRecentWatch(
        LocalWatchItem(
          videoId: manifest.videoId,
          videoSlug: manifest.videoSlug,
          title: manifest.videoTitle,
          posterUrl: resolvedPoster,
          episodeId: manifest.episodeId,
          episodeTitle: manifest.episodeTitle,
          sourceName: manifest.sourceName,
          progressSec: _startPosSec,
          durationSec: 0,
          updatedAtMs: DateTime.now().millisecondsSinceEpoch,
        ),
      );

      setState(() {
        _manifest = manifest;
        _detail = detail;
        _danmaku = dmList;
        _posterUrl = resolvedPoster;
        _selectedLineIdx = lineIdx;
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

  void _handleAutoFailover(String reason) {
    final detail = _detail;
    final manifest = _manifest;
    if (detail == null || manifest == null) return;

    _triedFailoverEpisodes.add(manifest.episodeId);

    // Find current episode number
    int currentEpNo = 1;
    for (final line in detail.playLines) {
      for (final ep in line.episodes) {
        if (ep.id == manifest.episodeId) {
          currentEpNo = ep.episodeNo;
          break;
        }
      }
    }

    // Locate untried alternate line matching same episodeNo (or first ep fallback)
    for (final line in detail.playLines) {
      if (line.source.code == manifest.sourceCode || line.episodes.isEmpty) continue;
      EpisodeModel candidate = line.episodes.first;
      for (final ep in line.episodes) {
        if (ep.episodeNo == currentEpNo) {
          candidate = ep;
          break;
        }
      }
      if (!_triedFailoverEpisodes.contains(candidate.id)) {
        _triedFailoverEpisodes.add(candidate.id);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('$reason，已自动切换至【${line.source.name}】')),
        );
        _loadEpisode(candidate.id, startSec: 0);
        return;
      }
    }

    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text('$reason，请手动切换下方其他线路或提交报错')),
    );
  }

  void _onProgress(int posSec, int durSec) {
    final m = _manifest;
    if (m == null) return;
    widget.storage.saveRecentWatch(
      LocalWatchItem(
        videoId: m.videoId,
        videoSlug: m.videoSlug,
        title: m.videoTitle,
        posterUrl: _posterUrl,
        episodeId: m.episodeId,
        episodeTitle: m.episodeTitle,
        sourceName: m.sourceName,
        progressSec: posSec,
        durationSec: durSec,
        updatedAtMs: DateTime.now().millisecondsSinceEpoch,
      ),
    );
    widget.api.syncHistory(
      videoId: m.videoId,
      episodeId: m.episodeId,
      progressSec: posSec,
      durationSec: durSec,
    );
  }

  Future<void> _sendDanmaku() async {
    final txt = _dmCtrl.text.trim();
    final m = _manifest;
    if (txt.isEmpty || m == null) return;
    final offset = _playerKey.currentState?.currentPositionSeconds ?? 0.0;
    try {
      await widget.api.postDanmaku(
        episodeId: m.episodeId,
        timeOffset: offset,
        content: txt,
      );
      _dmCtrl.clear();
      FocusScope.of(context).unfocus();
      _playerKey.currentState?.emitDanmaku(txt, color: Colors.white);
    } catch (e) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.toString())));
    }
  }

  Future<void> _openReportDialog() async {
    final m = _manifest;
    if (m == null) return;
    String reason = 'cannot_play';
    final detailCtrl = TextEditingController();
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModal) => AlertDialog(
          backgroundColor: AppTheme.bgSurface,
          title: Text('播放异常报错'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              InputDecorator(
                decoration: InputDecoration(
                  contentPadding: EdgeInsets.symmetric(horizontal: 12, vertical: 4),
                ),
                child: DropdownButtonHideUnderline(
                  child: DropdownButton<String>(
                    value: reason,
                    isExpanded: true,
                    dropdownColor: AppTheme.bgElevated,
                    items: [
                      DropdownMenuItem(value: 'cannot_play', child: Text('黑屏 / 无法播放 / 卡顿')),
                      DropdownMenuItem(value: 'wrong_episode', child: Text('集数错乱 / 放错影片')),
                      DropdownMenuItem(value: 'bad_quality', child: Text('画质模糊 / 音画不同步')),
                      DropdownMenuItem(value: 'other', child: Text('其他问题')),
                    ],
                    onChanged: (v) => setModal(() => reason = v ?? 'cannot_play'),
                  ),
                ),
              ),
              SizedBox(height: 12),
              TextField(
                controller: detailCtrl,
                maxLines: 2,
                decoration: InputDecoration(hintText: '补充说明（选填）'),
              ),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text('取消')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text('提交反馈')),
          ],
        ),
      ),
    );
    if (confirmed == true) {
      try {
        await widget.api.submitReport(
          videoId: m.videoId,
          episodeId: m.episodeId,
          sourceCode: m.sourceCode,
          reason: reason,
          detail: detailCtrl.text.trim(),
        );
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('报错工单已提交，站长将尽快处理')));
        }
      } catch (e) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.toString())));
        }
      }
    }
    detailCtrl.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: !_isFullscreen,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop && _isFullscreen) {
          _setFullscreen(false);
        }
      },
      child: Scaffold(
        backgroundColor: AppTheme.bgCanvas,
        body: _isFullscreen
            ? _buildPlayerBox(expanded: true)
            : SafeArea(
                child: Column(
                  children: [
                    AspectRatio(
                      aspectRatio: 16 / 9,
                      child: _buildPlayerBox(expanded: false),
                    ),
                    Expanded(child: _buildBelowPlayer()),
                  ],
                ),
              ),
      ),
    );
  }

  Widget _buildPlayerBox({required bool expanded}) {
    if (_loading) {
      return Container(
        color: Colors.black,
        alignment: Alignment.center,
        child: CircularProgressIndicator(color: AppTheme.brand),
      );
    }
    if (_error != null || _manifest == null) {
      return Container(
        color: Colors.black,
        padding: EdgeInsets.all(16),
        alignment: Alignment.center,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(_error ?? '播放解析失败', style: TextStyle(color: Colors.white70, fontSize: 13)),
            SizedBox(height: 10),
            FilledButton(
              onPressed: () => _loadEpisode(_currentEpisodeId),
              child: Text('重新尝试'),
            ),
          ],
        ),
      );
    }

    final m = _manifest!;
    return CinemaVideoPlayer(
      key: _playerKey,
      manifest: m,
      baseUrl: widget.api.baseUrl,
      initialPositionSec: _startPosSec,
      danmakuList: _danmaku,
      danmakuEnabled: _danmakuEnabled,
      isFullscreen: _isFullscreen,
      onToggleFullscreen: _setFullscreen,
      onToggleDanmaku: (enabled) {
        setState(() => _danmakuEnabled = enabled);
        widget.storage.setDanmakuEnabled(enabled);
      },
      onProgress: _onProgress,
      onFailoverNeeded: _handleAutoFailover,
      onNextEpisode: m.nextEpisodeId > 0
          ? () {
              _triedFailoverEpisodes.clear();
              _loadEpisode(m.nextEpisodeId, startSec: 0);
            }
          : null,
      onEnded: () {
        if (m.nextEpisodeId > 0) {
          _triedFailoverEpisodes.clear();
          _loadEpisode(m.nextEpisodeId, startSec: 0);
        }
      },
    );
  }

  Widget _buildBelowPlayer() {
    final m = _manifest;
    final detail = _detail;
    final lines = detail?.playLines ?? const <PlayLineGroup>[];
    final activeLine = lines.isNotEmpty ? lines[_selectedLineIdx.clamp(0, lines.length - 1)] : null;

    return ListView(
      padding: EdgeInsets.fromLTRB(14, 12, 14, 28),
      children: [
        if (m != null) ...[
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(m.videoTitle, style: TextStyle(fontSize: 17, fontWeight: FontWeight.w800)),
                    SizedBox(height: 3),
                    Text(
                      '${m.episodeTitle} · ${m.sourceName}',
                      style: TextStyle(color: AppTheme.textMuted, fontSize: 12.5),
                    ),
                  ],
                ),
              ),
              OutlinedButton.icon(
                onPressed: _openReportDialog,
                icon: Icon(Icons.flag_outlined, size: 15),
                label: Text('报错', style: TextStyle(fontSize: 12)),
                style: OutlinedButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                  side: BorderSide(color: AppTheme.borderSubtle),
                ),
              ),
            ],
          ),
          if (m.playback.playTip.isNotEmpty) ...[
            SizedBox(height: 10),
            Container(
              padding: EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: BoxDecoration(
                color: AppTheme.brandSoft,
                borderRadius: BorderRadius.circular(10),
              ),
              child: Text('提示：${m.playback.playTip}', style: TextStyle(color: Color(0xFFFECDD3), fontSize: 12)),
            ),
          ],
          SizedBox(height: 12),
          // Danmaku Input Row
          Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _dmCtrl,
                  textInputAction: TextInputAction.send,
                  onSubmitted: (_) => _sendDanmaku(),
                  decoration: InputDecoration(
                    hintText: '发一条弹幕参与实时互动...',
                    isDense: true,
                    prefixIcon: Icon(Icons.chat_bubble_outline_rounded, size: 18),
                  ),
                ),
              ),
              SizedBox(width: 8),
              FilledButton(
                onPressed: _sendDanmaku,
                style: FilledButton.styleFrom(backgroundColor: AppTheme.brand),
                child: Text('发送'),
              ),
            ],
          ),
          SizedBox(height: 16),
        ],

        // Play Line Switcher + Episodes
        if (lines.isNotEmpty) ...[
          Text('切换线路与选集', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800)),
          SizedBox(height: 8),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: List.generate(lines.length, (i) {
                final line = lines[i];
                return Padding(
                  padding: EdgeInsets.only(right: 8),
                  child: ChoiceChip(
                    label: Text('${line.source.name} (${line.episodes.length})'),
                    selected: _selectedLineIdx == i,
                    onSelected: (_) => setState(() => _selectedLineIdx = i),
                  ),
                );
              }),
            ),
          ),
          SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: (activeLine?.episodes ?? const <EpisodeModel>[]).map((ep) {
              final active = ep.id == _currentEpisodeId;
              return InkWell(
                borderRadius: BorderRadius.circular(9),
                onTap: () {
                  _triedFailoverEpisodes.clear();
                  _loadEpisode(ep.id, startSec: 0);
                },
                child: Container(
                  constraints: BoxConstraints(minWidth: 74),
                  padding: EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                  decoration: BoxDecoration(
                    color: active ? AppTheme.brand : AppTheme.bgElevated,
                    borderRadius: BorderRadius.circular(9),
                    border: Border.all(color: active ? AppTheme.brand : AppTheme.borderSubtle),
                  ),
                  child: Text(
                    ep.title,
                    textAlign: TextAlign.center,
                    style: TextStyle(
                      color: Colors.white,
                      fontSize: 12.5,
                      fontWeight: active ? FontWeight.w700 : FontWeight.w500,
                    ),
                  ),
                ),
              );
            }).toList(),
          ),
        ],
      ],
    );
  }
}
