import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:video_player/video_player.dart';
import 'package:wakelock_plus/wakelock_plus.dart';
import 'package:webview_flutter/webview_flutter.dart';
import '../models/models.dart';
import '../theme/app_theme.dart';

class CinemaVideoPlayer extends StatefulWidget {
  final PlayManifest manifest;
  final String baseUrl;
  final int initialPositionSec;
  final List<DanmakuItem> danmakuList;
  final bool danmakuEnabled;
  final bool isFullscreen;
  final ValueChanged<bool> onToggleFullscreen;
  final ValueChanged<bool> onToggleDanmaku;
  final void Function(int positionSec, int durationSec) onProgress;
  final VoidCallback? onEnded;
  final VoidCallback? onNextEpisode;
  final void Function(String reason)? onFailoverNeeded;

  const CinemaVideoPlayer({
    super.key,
    required this.manifest,
    required this.baseUrl,
    required this.initialPositionSec,
    required this.danmakuList,
    required this.danmakuEnabled,
    required this.isFullscreen,
    required this.onToggleFullscreen,
    required this.onToggleDanmaku,
    required this.onProgress,
    this.onEnded,
    this.onNextEpisode,
    this.onFailoverNeeded,
  });

  @override
  State<CinemaVideoPlayer> createState() => CinemaVideoPlayerState();
}

class _FlyingDanmaku {
  final String text;
  final Color color;
  final int lane;
  final DateTime startedAt;
  final bool selfSent;

  _FlyingDanmaku({
    required this.text,
    required this.color,
    required this.lane,
    required this.startedAt,
    this.selfSent = false,
  });
}

class CinemaVideoPlayerState extends State<CinemaVideoPlayer>
    with SingleTickerProviderStateMixin {
  VideoPlayerController? _vc;
  WebViewController? _webController;
  bool _isIframeMode = false;
  bool _loading = true;
  String? _errorText;

  bool _showControls = true;
  bool _isLocked = false;
  bool _isLongPressBoosting = false;
  double _playbackSpeed = 1.0;
  double _volume = 1.0;
  double _dimOverlay = 0.0; // 0 = full brightness, 0.65 = dimmed

  String? _gestureHint;
  Duration? _dragTargetPos;
  bool _seeking = false;

  Timer? _hideControlsTimer;
  Timer? _stallWatchdog;
  Timer? _progressSyncTimer;
  bool _endedFired = false;
  bool _failoverFired = false;
  int _activeParserIdx = 0;

  // Lightweight Danmaku ticker
  late final AnimationController _dmTicker;
  final List<_FlyingDanmaku> _activeDanmaku = [];
  int _lastDanmakuSec = -1;

  @override
  void initState() {
    super.initState();
    _dmTicker = AnimationController(vsync: this, duration: Duration(seconds: 60))..repeat();
    _initPlayback();
  }

  @override
  void didUpdateWidget(covariant CinemaVideoPlayer oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.manifest.episodeId != widget.manifest.episodeId ||
        oldWidget.manifest.playback.url != widget.manifest.playback.url ||
        oldWidget.manifest.playback.iframeUrl != widget.manifest.playback.iframeUrl) {
      _disposeControllers();
      _initPlayback();
    }
  }

  @override
  void dispose() {
    _dmTicker.dispose();
    _disposeControllers();
    WakelockPlus.disable();
    super.dispose();
  }

  void emitDanmaku(String text, {Color color = Colors.white}) {
    if (!mounted || !widget.danmakuEnabled) return;
    setState(() {
      _activeDanmaku.add(
        _FlyingDanmaku(
          text: text,
          color: color,
          lane: _activeDanmaku.length % 4,
          startedAt: DateTime.now(),
          selfSent: true,
        ),
      );
    });
  }

  double get currentPositionSeconds => (_vc?.value.position.inMilliseconds ?? 0) / 1000.0;

  void _disposeControllers() {
    _hideControlsTimer?.cancel();
    _stallWatchdog?.cancel();
    _progressSyncTimer?.cancel();
    _vc?.removeListener(_onVideoTick);
    _vc?.dispose();
    _vc = null;
    _webController = null;
  }

  Future<void> _initPlayback() async {
    _endedFired = false;
    _failoverFired = false;
    _activeParserIdx = 0;
    _lastDanmakuSec = -1;
    _activeDanmaku.clear();

    final pb = widget.manifest.playback;
    final resolvedUrl = pb.resolveStreamUrl(widget.baseUrl);
    if (resolvedUrl.isEmpty) {
      setState(() {
        _loading = false;
        _errorText = '当前线路播放地址为空';
      });
      _triggerFailover('播放地址为空');
      return;
    }

    WakelockPlus.enable();

    if (pb.mode == 'iframe') {
      _mountIframe(resolvedUrl);
      return;
    }

    setState(() {
      _isIframeMode = false;
      _loading = true;
      _errorText = null;
    });

    // 10-second initial stall watchdog -> auto failover to backup play line
    _stallWatchdog?.cancel();
    _stallWatchdog = Timer(Duration(seconds: 10), () {
      if (!mounted || _vc == null) return;
      if (!_vc!.value.isInitialized) {
        _triggerFailover('当前线路加载超时 (10s)');
      }
    });

    try {
      final controller = VideoPlayerController.networkUrl(
        Uri.parse(resolvedUrl),
        httpHeaders: {
          'User-Agent': 'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/126.0 Mobile Safari/537.36',
        },
        formatHint: pb.mode == 'mp4' ? VideoFormat.other : VideoFormat.hls,
      );
      _vc = controller;
      controller.addListener(_onVideoTick);
      await controller.initialize();
      if (!mounted || _vc != controller) return;

      _stallWatchdog?.cancel();
      if (widget.initialPositionSec > 5 &&
          controller.value.duration.inSeconds > widget.initialPositionSec + 10) {
        await controller.seekTo(Duration(seconds: widget.initialPositionSec));
      }
      await controller.setVolume(_volume);
      await controller.setPlaybackSpeed(_playbackSpeed);
      await controller.play();

      setState(() => _loading = false);
      _armHideControls();

      _progressSyncTimer?.cancel();
      _progressSyncTimer = Timer.periodic(Duration(seconds: 8), (_) {
        if (!mounted || _vc == null || !_vc!.value.isInitialized) return;
        final pos = _vc!.value.position.inSeconds;
        final dur = _vc!.value.duration.inSeconds;
        if (pos > 2) {
          widget.onProgress(pos, dur);
        }
      });
    } catch (e) {
      _stallWatchdog?.cancel();
      if (!mounted) return;
      setState(() {
        _loading = false;
        _errorText = '流媒体解码失败，正在尝试备用线路...';
      });
      _triggerFailover('当前线路解码异常');
    }
  }

  void _mountIframe(String url) {
    _stallWatchdog?.cancel();
    final ctrl = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..setBackgroundColor(Colors.black)
      ..loadRequest(Uri.parse(url));
    setState(() {
      _isIframeMode = true;
      _loading = false;
      _errorText = null;
      _webController = ctrl;
    });
  }

  void _triggerFailover(String reason) {
    if (_failoverFired) return;
    _failoverFired = true;
    widget.onFailoverNeeded?.call(reason);
  }

  void _onVideoTick() {
    final vc = _vc;
    if (!mounted || vc == null) return;
    final val = vc.value;

    if (val.hasError && !_failoverFired) {
      setState(() => _errorText = '播放中断，尝试切换备用线路...');
      _triggerFailover('播放流意外中断');
      return;
    }

    if (val.isInitialized) {
      final posSec = val.position.inSeconds;
      final durSec = val.duration.inSeconds;

      // Dispatch matching danmaku once per second
      if (widget.danmakuEnabled && val.isPlaying && posSec != _lastDanmakuSec) {
        _lastDanmakuSec = posSec;
        final now = DateTime.now();
        _activeDanmaku.removeWhere((d) => now.difference(d.startedAt).inSeconds > 8);
        for (final item in widget.danmakuList) {
          if (item.timeOffset.floor() == posSec) {
            _activeDanmaku.add(
              _FlyingDanmaku(
                text: item.content,
                color: _parseHexColor(item.color),
                lane: _activeDanmaku.length % 4,
                startedAt: now,
              ),
            );
          }
        }
      }

      if (durSec > 5 && posSec >= durSec - 1 && !_endedFired) {
        _endedFired = true;
        widget.onEnded?.call();
      }
    }

    if (!_seeking) {
      setState(() {});
    }
  }

  Color _parseHexColor(String hex) {
    final cleaned = hex.replaceFirst('#', '');
    if (cleaned.length == 6) {
      final v = int.tryParse('FF$cleaned', radix: 16);
      if (v != null) return Color(v);
    }
    return Colors.white;
  }

  void _armHideControls() {
    _hideControlsTimer?.cancel();
    _hideControlsTimer = Timer(Duration(seconds: 4), () {
      if (mounted && (_vc?.value.isPlaying ?? false) && !_seeking) {
        setState(() => _showControls = false);
      }
    });
  }

  void _toggleControls() {
    setState(() => _showControls = !_showControls);
    if (_showControls) _armHideControls();
  }

  void _togglePlayPause() {
    final vc = _vc;
    if (vc == null || !vc.value.isInitialized) return;
    if (vc.value.isPlaying) {
      vc.pause();
      setState(() => _showControls = true);
    } else {
      vc.play();
      _armHideControls();
      setState(() {});
    }
  }

  void _cycleSpeed() {
    const speeds = [0.75, 1.0, 1.25, 1.5, 2.0];
    final idx = speeds.indexOf(_playbackSpeed);
    final next = speeds[(idx + 1) % speeds.length];
    _playbackSpeed = next;
    _vc?.setPlaybackSpeed(next);
    _showTempHint('倍速 ${next}x');
    _armHideControls();
  }

  void _showTempHint(String msg) {
    setState(() => _gestureHint = msg);
    Future.delayed(Duration(milliseconds: 1100), () {
      if (mounted && _gestureHint == msg) {
        setState(() => _gestureHint = null);
      }
    });
  }

  String _fmtDuration(Duration d) {
    final total = d.inSeconds < 0 ? 0 : d.inSeconds;
    final h = total ~/ 3600;
    final m = (total % 3600) ~/ 60;
    final s = total % 60;
    final mm = m.toString().padLeft(2, '0');
    final ss = s.toString().padLeft(2, '0');
    return h > 0 ? '$h:$mm:$ss' : '$mm:$ss';
  }

  @override
  Widget build(BuildContext context) {
    if (_isIframeMode && _webController != null) {
      return _buildIframeStage();
    }

    final vc = _vc;
    final initialized = vc != null && vc.value.isInitialized;
    final pos = _dragTargetPos ?? (initialized ? vc.value.position : Duration.zero);
    final dur = initialized ? vc.value.duration : Duration.zero;
    final isBuffering = initialized && vc.value.isBuffering;
    final introEnd = widget.manifest.playback.introEndSec;
    final showSkipIntro = initialized && introEnd > 0 && pos.inSeconds > 2 && pos.inSeconds < introEnd;

    return Container(
      color: Colors.black,
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (initialized)
            Center(
              child: AspectRatio(
                aspectRatio: vc.value.aspectRatio > 0 ? vc.value.aspectRatio : 16 / 9,
                child: VideoPlayer(vc),
              ),
            ),

          // Software dimming overlay for left-swipe brightness gesture
          if (_dimOverlay > 0)
            IgnorePointer(
              child: Container(color: Colors.black.withValues(alpha: _dimOverlay)),
            ),

          // Lightweight Real-Time Danmaku Layer
          if (widget.danmakuEnabled && _activeDanmaku.isNotEmpty)
            IgnorePointer(
              child: AnimatedBuilder(
                animation: _dmTicker,
                builder: (context, _) => _buildDanmakuOverlay(),
              ),
            ),

          // Gesture Layer (Tap / DoubleTap / Horizontal Seek / Vertical Brightness & Volume / Long-Press 2x)
          Positioned.fill(
            child: GestureDetector(
              behavior: HitTestBehavior.translucent,
              onTap: _toggleControls,
              onDoubleTap: _isLocked ? null : _togglePlayPause,
              onLongPressStart: _isLocked
                  ? null
                  : (_) {
                      if (vc == null || !vc.value.isPlaying) return;
                      HapticFeedback.lightImpact();
                      vc.setPlaybackSpeed(2.0);
                      setState(() => _isLongPressBoosting = true);
                    },
              onLongPressEnd: _isLocked
                  ? null
                  : (_) {
                      if (_isLongPressBoosting) {
                        vc?.setPlaybackSpeed(_playbackSpeed);
                        setState(() => _isLongPressBoosting = false);
                      }
                    },
              onHorizontalDragStart: _isLocked
                  ? null
                  : (_) {
                      if (!initialized) return;
                      _seeking = true;
                      _dragTargetPos = vc.value.position;
                    },
              onHorizontalDragUpdate: _isLocked
                  ? null
                  : (details) {
                      if (!initialized || _dragTargetPos == null) return;
                      final deltaSec = (details.delta.dx * 0.45).round();
                      final nextSec = (_dragTargetPos!.inSeconds + deltaSec).clamp(0, dur.inSeconds);
                      setState(() {
                        _dragTargetPos = Duration(seconds: nextSec);
                        _gestureHint = '${_fmtDuration(_dragTargetPos!)} / ${_fmtDuration(dur)}';
                      });
                    },
              onHorizontalDragEnd: _isLocked
                  ? null
                  : (_) {
                      if (_dragTargetPos != null && vc != null) {
                        vc.seekTo(_dragTargetPos!);
                      }
                      setState(() {
                        _seeking = false;
                        _dragTargetPos = null;
                        _gestureHint = null;
                      });
                      _armHideControls();
                    },
              onVerticalDragUpdate: _isLocked
                  ? null
                  : (details) {
                      final box = context.findRenderObject() as RenderBox?;
                      if (box == null) return;
                      final isLeft = details.localPosition.dx < box.size.width / 2;
                      final delta = -details.delta.dy / box.size.height;
                      if (isLeft) {
                        _dimOverlay = (_dimOverlay - delta).clamp(0.0, 0.65);
                        final brightPct = (((0.65 - _dimOverlay) / 0.65) * 100).round();
                        setState(() => _gestureHint = '画面亮度 $brightPct%');
                      } else {
                        _volume = (_volume + delta).clamp(0.0, 1.0);
                        _vc?.setVolume(_volume);
                        setState(() => _gestureHint = '音量 ${(_volume * 100).round()}%');
                      }
                    },
              onVerticalDragEnd: _isLocked
                  ? null
                  : (_) => Future.delayed(Duration(milliseconds: 500), () {
                        if (mounted) setState(() => _gestureHint = null);
                      }),
            ),
          ),

          // Loading / Buffering / Error Indicator
          if (_loading || isBuffering)
            Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  CircularProgressIndicator(color: AppTheme.brand, strokeWidth: 2.6),
                  SizedBox(height: 10),
                  Text(
                    _loading ? '正在连接 ${widget.manifest.sourceName}...' : '正在缓冲...',
                    style: TextStyle(color: Colors.white70, fontSize: 12),
                  ),
                ],
              ),
            ),

          if (_errorText != null && !_loading)
            Center(
              child: Container(
                padding: EdgeInsets.symmetric(horizontal: 18, vertical: 12),
                decoration: BoxDecoration(
                  color: Colors.black.withValues(alpha: 0.78),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(_errorText!, style: TextStyle(color: Colors.white, fontSize: 13)),
                    SizedBox(height: 8),
                    FilledButton.tonal(
                      onPressed: _initPlayback,
                      child: Text('重新加载'),
                    ),
                  ],
                ),
              ),
            ),

          // Long-press 2x Speed Pill
          if (_isLongPressBoosting)
            Positioned(
              top: 16,
              left: 0,
              right: 0,
              child: Center(
                child: Container(
                  padding: EdgeInsets.symmetric(horizontal: 12, vertical: 5),
                  decoration: BoxDecoration(
                    color: AppTheme.brand.withValues(alpha: 0.9),
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Text('2.0x 极速播放中', style: TextStyle(color: Colors.white, fontSize: 12, fontWeight: FontWeight.w700)),
                ),
              ),
            ),

          // Center Gesture Feedback Pill
          if (_gestureHint != null)
            Center(
              child: Container(
                padding: EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                decoration: BoxDecoration(
                  color: Colors.black.withValues(alpha: 0.72),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Text(
                  _gestureHint!,
                  style: TextStyle(color: Colors.white, fontSize: 14, fontWeight: FontWeight.w700),
                ),
              ),
            ),

          // Skip Intro Floating Button
          if (showSkipIntro && !_isLocked)
            Positioned(
              right: 14,
              bottom: 62,
              child: FilledButton.icon(
                style: FilledButton.styleFrom(
                  backgroundColor: Colors.black.withValues(alpha: 0.72),
                  foregroundColor: Colors.white,
                  padding: EdgeInsets.symmetric(horizontal: 12, vertical: 6),
                ),
                onPressed: () => vc.seekTo(Duration(seconds: introEnd)),
                icon: Icon(Icons.fast_forward_rounded, size: 16),
                label: Text('跳过片头', style: TextStyle(fontSize: 12)),
              ),
            ),

          // Screen Lock Toggle when Controls Visible
          if (_showControls)
            Positioned(
              left: 10,
              top: 0,
              bottom: 0,
              child: Center(
                child: IconButton(
                  style: IconButton.styleFrom(backgroundColor: Colors.black45),
                  icon: Icon(_isLocked ? Icons.lock_rounded : Icons.lock_open_rounded, color: Colors.white, size: 20),
                  onPressed: () {
                    setState(() => _isLocked = !_isLocked);
                    _armHideControls();
                  },
                ),
              ),
            ),

          // Top & Bottom Controls Overlay (Hidden while locked)
          if (_showControls && !_isLocked) ...[
            Positioned(
              top: 0,
              left: 0,
              right: 0,
              child: Container(
                padding: EdgeInsets.symmetric(horizontal: 8, vertical: 6),
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    colors: [Colors.black.withValues(alpha: 0.75), Colors.transparent],
                  ),
                ),
                child: Row(
                  children: [
                    IconButton(
                      icon: Icon(Icons.arrow_back_ios_new_rounded, color: Colors.white, size: 18),
                      onPressed: () {
                        if (widget.isFullscreen) {
                          widget.onToggleFullscreen(false);
                        } else {
                          Navigator.of(context).maybePop();
                        }
                      },
                    ),
                    Expanded(
                      child: Text(
                        '${widget.manifest.videoTitle} · ${widget.manifest.episodeTitle}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: Colors.white, fontSize: 13.5, fontWeight: FontWeight.w600),
                      ),
                    ),
                    Container(
                      padding: EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                      decoration: BoxDecoration(
                        color: AppTheme.brand.withValues(alpha: 0.85),
                        borderRadius: BorderRadius.circular(6),
                      ),
                      child: Text(widget.manifest.sourceName, style: TextStyle(color: Colors.white, fontSize: 11)),
                    ),
                    SizedBox(width: 6),
                  ],
                ),
              ),
            ),
            Positioned(
              left: 0,
              right: 0,
              bottom: 0,
              child: Container(
                padding: EdgeInsets.fromLTRB(8, 12, 8, 6),
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.bottomCenter,
                    end: Alignment.topCenter,
                    colors: [Colors.black.withValues(alpha: 0.82), Colors.transparent],
                  ),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    SliderTheme(
                      data: SliderThemeData(
                        trackHeight: 2.5,
                        thumbShape: RoundSliderThumbShape(enabledThumbRadius: 5.5),
                        overlayShape: RoundSliderOverlayShape(overlayRadius: 12),
                        activeTrackColor: AppTheme.brand,
                        inactiveTrackColor: Colors.white24,
                        thumbColor: Colors.white,
                      ),
                      child: Slider(
                        value: dur.inMilliseconds > 0
                            ? pos.inMilliseconds.clamp(0, dur.inMilliseconds).toDouble()
                            : 0.0,
                        max: dur.inMilliseconds > 0 ? dur.inMilliseconds.toDouble() : 1.0,
                        onChangeStart: (_) => _seeking = true,
                        onChanged: (v) => setState(() => _dragTargetPos = Duration(milliseconds: v.round())),
                        onChangeEnd: (v) {
                          vc?.seekTo(Duration(milliseconds: v.round()));
                          setState(() {
                            _seeking = false;
                            _dragTargetPos = null;
                          });
                          _armHideControls();
                        },
                      ),
                    ),
                    Row(
                      children: [
                        IconButton(
                          visualDensity: VisualDensity.compact,
                          icon: Icon(
                            (initialized && vc.value.isPlaying)
                                ? Icons.pause_rounded
                                : Icons.play_arrow_rounded,
                            color: Colors.white,
                          ),
                          onPressed: _togglePlayPause,
                        ),
                        if (widget.onNextEpisode != null)
                          IconButton(
                            visualDensity: VisualDensity.compact,
                            icon: Icon(Icons.skip_next_rounded, color: Colors.white),
                            onPressed: widget.onNextEpisode,
                            tooltip: '下一集',
                          ),
                        Text(
                          '${_fmtDuration(pos)} / ${_fmtDuration(dur)}',
                          style: TextStyle(color: Colors.white70, fontSize: 11.5),
                        ),
                        Spacer(),
                        TextButton(
                          onPressed: () => widget.onToggleDanmaku(!widget.danmakuEnabled),
                          style: TextButton.styleFrom(
                            padding: EdgeInsets.symmetric(horizontal: 6),
                            minimumSize: Size(0, 30),
                          ),
                          child: Text(
                            widget.danmakuEnabled ? '弹幕开' : '弹幕关',
                            style: TextStyle(
                              color: widget.danmakuEnabled ? AppTheme.brand : Colors.white54,
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                        TextButton(
                          onPressed: _cycleSpeed,
                          style: TextButton.styleFrom(
                            padding: EdgeInsets.symmetric(horizontal: 6),
                            minimumSize: Size(0, 30),
                          ),
                          child: Text(
                            '${_playbackSpeed}x',
                            style: TextStyle(color: Colors.white, fontSize: 12, fontWeight: FontWeight.w600),
                          ),
                        ),
                        IconButton(
                          visualDensity: VisualDensity.compact,
                          icon: Icon(
                            widget.isFullscreen ? Icons.fullscreen_exit_rounded : Icons.fullscreen_rounded,
                            color: Colors.white,
                          ),
                          onPressed: () => widget.onToggleFullscreen(!widget.isFullscreen),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildDanmakuOverlay() {
    final now = DateTime.now();
    return LayoutBuilder(
      builder: (context, constraints) {
        final w = constraints.maxWidth;
        final children = <Widget>[];
        for (final dm in _activeDanmaku) {
          final elapsedMs = now.difference(dm.startedAt).inMilliseconds;
          const totalMs = 7500;
          if (elapsedMs < 0 || elapsedMs > totalMs) continue;
          final progress = elapsedMs / totalMs;
          final x = w - progress * (w + 260);
          final y = 14.0 + dm.lane * 26.0;
          children.add(
            Positioned(
              left: x,
              top: y,
              child: Container(
                padding: dm.selfSent ? EdgeInsets.symmetric(horizontal: 6, vertical: 1) : EdgeInsets.zero,
                decoration: dm.selfSent
                    ? BoxDecoration(
                        border: Border.all(color: AppTheme.brand, width: 1),
                        borderRadius: BorderRadius.circular(4),
                      )
                    : null,
                child: Text(
                  dm.text,
                  style: TextStyle(
                    color: dm.color,
                    fontSize: 14,
                    fontWeight: FontWeight.w600,
                    shadows: [Shadow(color: Colors.black, blurRadius: 3)],
                  ),
                ),
              ),
            ),
          );
        }
        return Stack(children: children);
      },
    );
  }

  Widget _buildIframeStage() {
    final pb = widget.manifest.playback;
    final parsers = <String>[
      if (pb.iframeUrl.isNotEmpty) pb.iframeUrl,
      ...pb.fallbackParsers,
    ];
    return Container(
      color: Colors.black,
      child: Stack(
        children: [
          WebViewWidget(controller: _webController!),
          Positioned(
            top: 6,
            left: 6,
            child: IconButton(
              style: IconButton.styleFrom(backgroundColor: Colors.black54),
              icon: Icon(Icons.arrow_back_ios_new_rounded, color: Colors.white, size: 17),
              onPressed: () {
                if (widget.isFullscreen) {
                  widget.onToggleFullscreen(false);
                } else {
                  Navigator.of(context).maybePop();
                }
              },
            ),
          ),
          Positioned(
            top: 6,
            right: 6,
            child: Row(
              children: [
                if (parsers.length > 1)
                  FilledButton.tonal(
                    style: FilledButton.styleFrom(
                      backgroundColor: Colors.black54,
                      foregroundColor: Colors.white,
                      padding: EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                    ),
                    onPressed: () {
                      _activeParserIdx = (_activeParserIdx + 1) % parsers.length;
                      _webController?.loadRequest(Uri.parse(parsers[_activeParserIdx]));
                      setState(() {});
                    },
                    child: Text('切备用解析 (${_activeParserIdx + 1}/${parsers.length})', style: TextStyle(fontSize: 11)),
                  ),
                SizedBox(width: 6),
                IconButton(
                  style: IconButton.styleFrom(backgroundColor: Colors.black54),
                  icon: Icon(
                    widget.isFullscreen ? Icons.fullscreen_exit_rounded : Icons.fullscreen_rounded,
                    color: Colors.white,
                    size: 20,
                  ),
                  onPressed: () => widget.onToggleFullscreen(!widget.isFullscreen),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
