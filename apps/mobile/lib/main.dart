import 'package:flutter/material.dart';
import 'package:url_launcher/url_launcher.dart';
import 'config/app_config.dart';
import 'models/models.dart';
import 'pages/explore_page.dart';
import 'pages/home_page.dart';
import 'pages/profile_page.dart';
import 'services/api_client.dart';
import 'services/storage_service.dart';
import 'theme/app_theme.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final storage = StorageService();
  await storage.init();
  final api = OpenVodApiClient(storage);
  runApp(OpenVodMobileApp(storage: storage, api: api));
}

class OpenVodMobileApp extends StatelessWidget {
  final StorageService storage;
  final OpenVodApiClient api;

  const OpenVodMobileApp({super.key, required this.storage, required this.api});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: AppConfig.defaultAppName,
      debugShowCheckedModeBanner: false,
      theme: AppTheme.darkTheme(),
      home: MainShell(storage: storage, api: api),
    );
  }
}

class MainShell extends StatefulWidget {
  final StorageService storage;
  final OpenVodApiClient api;

  const MainShell({super.key, required this.storage, required this.api});

  @override
  State<MainShell> createState() => _MainShellState();
}

class _MainShellState extends State<MainShell> {
  final GlobalKey<HomePageState> _homeKey = GlobalKey();
  int _tabIndex = 0;
  int _reloadNonce = 0;
  String _appName = AppConfig.defaultAppName;
  String _announcement = '';

  @override
  void initState() {
    super.initState();
    _checkRemoteConfig();
  }

  Future<void> _checkRemoteConfig() async {
    final cfg = await widget.api.getAppConfig();
    if (!mounted || cfg == null) return;
    setState(() {
      if (cfg.appName.isNotEmpty) _appName = cfg.appName;
      _announcement = cfg.announcement;
    });

    final mustUpgrade = cfg.forceUpdate && AppConfig.isNewerVersion(cfg.latestVersion, AppConfig.appVersion);
    final hasNewer = AppConfig.isNewerVersion(cfg.latestVersion, AppConfig.appVersion);
    if (hasNewer) {
      _showUpdateDialog(cfg, force: mustUpgrade);
    }
  }

  void _showUpdateDialog(AppRemoteConfig cfg, {required bool force}) {
    showDialog<void>(
      context: context,
      barrierDismissible: !force,
      builder: (ctx) => PopScope(
        canPop: !force,
        child: AlertDialog(
          backgroundColor: AppTheme.bgSurface,
          title: Text('发现新版本 v${cfg.latestVersion}'),
          content: Text(cfg.releaseNotes.isNotEmpty ? cfg.releaseNotes : '新版本包含播放优化与体验升级，建议立即安装。'),
          actions: [
            if (!force)
              TextButton(onPressed: () => Navigator.pop(ctx), child: Text('稍后再说')),
            FilledButton(
              style: FilledButton.styleFrom(backgroundColor: AppTheme.brand),
              onPressed: () {
                final url = cfg.androidDownloadUrl.isNotEmpty
                    ? cfg.androidDownloadUrl
                    : '${widget.api.baseUrl}/app';
                launchUrl(Uri.parse(url), mode: LaunchMode.externalApplication);
              },
              child: Text('立即更新'),
            ),
          ],
        ),
      ),
    );
  }

  void _onServerChanged() {
    setState(() {
      _reloadNonce++;
      _tabIndex = 0;
    });
    _checkRemoteConfig();
  }

  @override
  Widget build(BuildContext context) {
    final pages = [
      HomePage(
        key: _homeKey,
        api: widget.api,
        storage: widget.storage,
        appName: _appName,
        announcement: _announcement,
      ),
      ExplorePage(
        key: ValueKey('explore-$_reloadNonce'),
        api: widget.api,
        storage: widget.storage,
        rankingMode: false,
      ),
      ExplorePage(
        key: ValueKey('rank-$_reloadNonce'),
        api: widget.api,
        storage: widget.storage,
        rankingMode: true,
      ),
      ProfilePage(
        key: ValueKey('profile-$_reloadNonce'),
        api: widget.api,
        storage: widget.storage,
        onServerChanged: _onServerChanged,
      ),
    ];

    return Scaffold(
      body: IndexedStack(index: _tabIndex, children: pages),
      bottomNavigationBar: BottomNavigationBar(
        currentIndex: _tabIndex,
        onTap: (i) {
          setState(() => _tabIndex = i);
          if (i == 0) _homeKey.currentState?.refreshHistory();
        },
        items: [
          BottomNavigationBarItem(icon: Icon(Icons.home_rounded), label: '首页'),
          BottomNavigationBarItem(icon: Icon(Icons.grid_view_rounded), label: '片库'),
          BottomNavigationBarItem(icon: Icon(Icons.local_fire_department_rounded), label: '榜单'),
          BottomNavigationBarItem(icon: Icon(Icons.person_rounded), label: '我的'),
        ],
      ),
    );
  }
}
