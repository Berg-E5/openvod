import 'package:flutter/material.dart';
import '../models/models.dart';
import '../services/api_client.dart';
import '../services/storage_service.dart';
import '../theme/app_theme.dart';
import '../widgets/poster_card.dart';
import 'video_detail_page.dart';

class SearchPage extends StatefulWidget {
  final OpenVodApiClient api;
  final StorageService storage;

  const SearchPage({super.key, required this.api, required this.storage});

  @override
  State<SearchPage> createState() => _SearchPageState();
}

class _SearchPageState extends State<SearchPage> {
  final TextEditingController _ctrl = TextEditingController();
  List<String> _hotKeywords = const [];
  List<String> _history = const [];
  List<VideoItem> _results = const [];
  bool _searched = false;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    _history = widget.storage.getSearchHistory();
    _loadHot();
  }

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  Future<void> _loadHot() async {
    final hot = await widget.api.getHotSearches();
    if (mounted) setState(() => _hotKeywords = hot);
  }

  Future<void> _runSearch(String raw) async {
    final kw = raw.trim();
    if (kw.isEmpty) return;
    _ctrl.text = kw;
    FocusScope.of(context).unfocus();
    await widget.storage.addSearchHistory(kw);
    setState(() {
      _history = widget.storage.getSearchHistory();
      _loading = true;
      _searched = true;
    });
    try {
      final res = await widget.api.listVideos(keyword: kw, pageSize: 36);
      if (!mounted) return;
      setState(() {
        _results = res.items;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() => _loading = false);
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.toString())));
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        titleSpacing: 0,
        title: Padding(
          padding: EdgeInsets.only(right: 12),
          child: TextField(
            controller: _ctrl,
            autofocus: true,
            textInputAction: TextInputAction.search,
            onSubmitted: _runSearch,
            decoration: InputDecoration(
              hintText: '搜索片名、演员、导演...',
              prefixIcon: Icon(Icons.search_rounded, size: 20),
              suffixIcon: _ctrl.text.isNotEmpty
                  ? IconButton(
                      icon: Icon(Icons.clear_rounded, size: 18),
                      onPressed: () {
                        _ctrl.clear();
                        setState(() {
                          _searched = false;
                          _results = const [];
                        });
                      },
                    )
                  : null,
              isDense: true,
            ),
            onChanged: (_) => setState(() {}),
          ),
        ),
      ),
      body: _searched ? _buildResults() : _buildSuggestions(),
    );
  }

  Widget _buildSuggestions() {
    return ListView(
      padding: EdgeInsets.all(16),
      children: [
        if (_history.isNotEmpty) ...[
          Row(
            children: [
              Text('搜索历史', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w700)),
              Spacer(),
              TextButton(
                onPressed: () async {
                  await widget.storage.clearSearchHistory();
                  setState(() => _history = const []);
                },
                child: Text('清空', style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
              ),
            ],
          ),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: _history
                .map((h) => ActionChip(label: Text(h), onPressed: () => _runSearch(h)))
                .toList(),
          ),
          SizedBox(height: 20),
        ],
        if (_hotKeywords.isNotEmpty) ...[
          Text('全站热搜', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w700)),
          SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: _hotKeywords
                .map(
                  (k) => ActionChip(
                    avatar: Icon(Icons.local_fire_department_rounded, size: 15, color: AppTheme.brand),
                    label: Text(k),
                    onPressed: () => _runSearch(k),
                  ),
                )
                .toList(),
          ),
        ],
      ],
    );
  }

  Widget _buildResults() {
    if (_loading) return Center(child: CircularProgressIndicator(color: AppTheme.brand));
    if (_results.isEmpty) {
      return Center(child: Text('未找到相关影片，换个关键词试试', style: TextStyle(color: AppTheme.textMuted)));
    }
    return GridView.builder(
      padding: EdgeInsets.all(14),
      itemCount: _results.length,
      gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
        crossAxisCount: 3,
        mainAxisSpacing: 14,
        crossAxisSpacing: 10,
        childAspectRatio: 0.57,
      ),
      itemBuilder: (_, idx) => PosterCard(
        video: _results[idx],
        baseUrl: widget.api.baseUrl,
        onTap: () => Navigator.of(context).push(
          MaterialPageRoute(
            builder: (_) => VideoDetailPage(api: widget.api, storage: widget.storage, slug: _results[idx].slug),
          ),
        ),
      ),
    );
  }
}
