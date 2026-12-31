import 'package:flutter/material.dart';
import '../models/models.dart';
import '../services/api_client.dart';
import '../services/storage_service.dart';
import '../theme/app_theme.dart';
import '../widgets/poster_card.dart';
import 'video_detail_page.dart';

class ExplorePage extends StatefulWidget {
  final OpenVodApiClient api;
  final StorageService storage;
  final bool rankingMode;

  const ExplorePage({
    super.key,
    required this.api,
    required this.storage,
    this.rankingMode = false,
  });

  @override
  State<ExplorePage> createState() => _ExplorePageState();
}

class _ExplorePageState extends State<ExplorePage> {
  final ScrollController _scroll = ScrollController();

  List<CategoryModel> _categories = const [];
  String _selectedCatSlug = '';
  String _selectedSort = 'latest';
  String _rankPeriod = 'week';

  final List<VideoItem> _items = [];
  int _page = 1;
  int _totalPages = 1;
  bool _loading = true;
  bool _loadingMore = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_onScroll);
    _bootstrap();
  }

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (widget.rankingMode || _loadingMore || _page >= _totalPages) return;
    if (_scroll.position.pixels >= _scroll.position.maxScrollExtent - 280) {
      _loadPage(_page + 1);
    }
  }

  Future<void> _bootstrap() async {
    if (!widget.rankingMode) {
      try {
        final cats = await widget.api.getCategories();
        if (mounted) {
          setState(() => _categories = cats.where((c) => c.parentId == 0).toList());
        }
      } catch (_) {}
    }
    await _loadPage(1, reset: true);
  }

  Future<void> _loadPage(int page, {bool reset = false}) async {
    setState(() {
      if (reset) {
        _loading = true;
        _error = null;
      } else {
        _loadingMore = true;
      }
    });
    try {
      if (widget.rankingMode) {
        final list = await widget.api.getRankings(period: _rankPeriod);
        if (!mounted) return;
        setState(() {
          _items
            ..clear()
            ..addAll(list);
          _page = 1;
          _totalPages = 1;
          _loading = false;
          _loadingMore = false;
        });
      } else {
        final res = await widget.api.listVideos(
          categorySlug: _selectedCatSlug,
          sort: _selectedSort,
          page: page,
          pageSize: 24,
        );
        if (!mounted) return;
        setState(() {
          if (reset) _items.clear();
          _items.addAll(res.items);
          _page = res.page;
          _totalPages = res.totalPages;
          _loading = false;
          _loadingMore = false;
        });
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _loading = false;
        _loadingMore = false;
      });
    }
  }

  void _openVideo(String slug) {
    Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => VideoDetailPage(api: widget.api, storage: widget.storage, slug: slug),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text(widget.rankingMode ? '热播排行榜' : '片库筛选')),
      body: Column(
        children: [
          if (widget.rankingMode) _buildRankTabs() else _buildFilterBars(),
          Expanded(
            child: RefreshIndicator(
              color: AppTheme.brand,
              onRefresh: () => _loadPage(1, reset: true),
              child: _buildList(),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildRankTabs() {
    const periods = [
      ('day', '今日热播'),
      ('week', '本周热榜'),
      ('month', '本月飙升'),
      ('rating', '高分口碑'),
    ];
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      padding: EdgeInsets.symmetric(horizontal: 14, vertical: 8),
      child: Row(
        children: periods.map((p) {
          final active = _rankPeriod == p.$1;
          return Padding(
            padding: EdgeInsets.only(right: 8),
            child: ChoiceChip(
              label: Text(p.$2),
              selected: active,
              onSelected: (_) {
                if (_rankPeriod == p.$1) return;
                setState(() => _rankPeriod = p.$1);
                _loadPage(1, reset: true);
              },
            ),
          );
        }).toList(),
      ),
    );
  }

  Widget _buildFilterBars() {
    const sorts = [
      ('latest', '最新更新'),
      ('hot', '最热播放'),
      ('rating', '高分精选'),
    ];
    return Column(
      children: [
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          padding: EdgeInsets.fromLTRB(14, 6, 14, 4),
          child: Row(
            children: [
              Padding(
                padding: EdgeInsets.only(right: 8),
                child: ChoiceChip(
                  label: Text('全部'),
                  selected: _selectedCatSlug.isEmpty,
                  onSelected: (_) {
                    setState(() => _selectedCatSlug = '');
                    _loadPage(1, reset: true);
                  },
                ),
              ),
              ..._categories.map(
                (c) => Padding(
                  padding: EdgeInsets.only(right: 8),
                  child: ChoiceChip(
                    label: Text(c.name),
                    selected: _selectedCatSlug == c.slug,
                    onSelected: (_) {
                      setState(() => _selectedCatSlug = c.slug);
                      _loadPage(1, reset: true);
                    },
                  ),
                ),
              ),
            ],
          ),
        ),
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          padding: EdgeInsets.fromLTRB(14, 2, 14, 8),
          child: Row(
            children: sorts.map((s) {
              final active = _selectedSort == s.$1;
              return Padding(
                padding: EdgeInsets.only(right: 8),
                child: FilterChip(
                  label: Text(s.$2, style: TextStyle(fontSize: 12)),
                  selected: active,
                  showCheckmark: false,
                  onSelected: (_) {
                    setState(() => _selectedSort = s.$1);
                    _loadPage(1, reset: true);
                  },
                ),
              );
            }).toList(),
          ),
        ),
      ],
    );
  }

  Widget _buildList() {
    if (_loading) {
      return Center(child: CircularProgressIndicator(color: AppTheme.brand));
    }
    if (_error != null && _items.isEmpty) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(_error!, style: TextStyle(color: AppTheme.textMuted)),
            SizedBox(height: 10),
            FilledButton(onPressed: () => _loadPage(1, reset: true), child: Text('重试')),
          ],
        ),
      );
    }
    if (_items.isEmpty) {
      return Center(child: Text('暂无匹配影片', style: TextStyle(color: AppTheme.textMuted)));
    }

    if (widget.rankingMode) {
      return ListView.separated(
        padding: EdgeInsets.fromLTRB(14, 6, 14, 24),
        itemCount: _items.length,
        separatorBuilder: (_, __) => SizedBox(height: 10),
        itemBuilder: (context, idx) {
          final v = _items[idx];
          final badgeColor = idx == 0
              ? Color(0xFFF59E0B)
              : idx == 1
                  ? Color(0xFF94A3B8)
                  : idx == 2
                      ? Color(0xFFB45309)
                      : AppTheme.bgElevated;
          return InkWell(
            borderRadius: BorderRadius.circular(12),
            onTap: () => _openVideo(v.slug),
            child: Container(
              padding: EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: AppTheme.bgSurface,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: AppTheme.borderSubtle),
              ),
              child: Row(
                children: [
                  Container(
                    width: 28,
                    height: 28,
                    alignment: Alignment.center,
                    decoration: BoxDecoration(
                      color: badgeColor,
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Text(
                      '${idx + 1}',
                      style: TextStyle(
                        color: idx < 2 ? Colors.black : Colors.white,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                  ),
                  SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(v.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14.5)),
                        SizedBox(height: 4),
                        Text(
                          [
                            if (v.releaseYear > 0) '${v.releaseYear}',
                            if (v.region.isNotEmpty) v.region,
                            if (v.remarks.isNotEmpty) v.remarks,
                          ].join(' · '),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(color: AppTheme.textMuted, fontSize: 12),
                        ),
                      ],
                    ),
                  ),
                  if (v.rating > 0)
                    Text('★ ${v.rating.toStringAsFixed(1)}', style: TextStyle(color: AppTheme.accentGold, fontWeight: FontWeight.w700)),
                ],
              ),
            ),
          );
        },
      );
    }

    return CustomScrollView(
      controller: _scroll,
      slivers: [
        SliverPadding(
          padding: EdgeInsets.fromLTRB(14, 4, 14, 16),
          sliver: SliverGrid(
            delegate: SliverChildBuilderDelegate(
              (context, idx) => PosterCard(
                video: _items[idx],
                baseUrl: widget.api.baseUrl,
                onTap: () => _openVideo(_items[idx].slug),
              ),
              childCount: _items.length,
            ),
            gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
              crossAxisCount: 3,
              mainAxisSpacing: 14,
              crossAxisSpacing: 10,
              childAspectRatio: 0.57,
            ),
          ),
        ),
        if (_loadingMore)
          SliverToBoxAdapter(
            child: Padding(
              padding: EdgeInsets.symmetric(vertical: 16),
              child: Center(child: CircularProgressIndicator(color: AppTheme.brand, strokeWidth: 2)),
            ),
          ),
      ],
    );
  }
}
