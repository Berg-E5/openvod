import 'package:flutter/material.dart';
import 'package:url_launcher/url_launcher.dart';
import '../config/app_config.dart';
import '../models/models.dart';
import '../services/api_client.dart';
import '../services/storage_service.dart';
import '../theme/app_theme.dart';
import 'player_page.dart';
import 'video_detail_page.dart';

class ProfilePage extends StatefulWidget {
  final OpenVodApiClient api;
  final StorageService storage;
  final VoidCallback onServerChanged;

  const ProfilePage({
    super.key,
    required this.api,
    required this.storage,
    required this.onServerChanged,
  });

  @override
  State<ProfilePage> createState() => _ProfilePageState();
}

class _ProfilePageState extends State<ProfilePage> {
  UserProfile? _user;
  bool _loadingUser = false;
  List<LocalWatchItem> _watches = const [];
  List<LocalFavItem> _favs = const [];

  @override
  void initState() {
    super.initState();
    _refresh();
  }

  Future<void> _refresh() async {
    setState(() {
      _watches = widget.storage.getRecentWatches();
      _favs = widget.storage.getLocalFavorites();
    });
    if (widget.storage.token.isNotEmpty) {
      setState(() => _loadingUser = true);
      try {
        final u = await widget.api.getMe();
        if (mounted) setState(() => _user = u);
      } catch (_) {
        if (mounted) setState(() => _user = null);
      } finally {
        if (mounted) setState(() => _loadingUser = false);
      }
    } else {
      setState(() => _user = null);
    }
  }

  Future<void> _openAuthSheet({bool registerMode = false}) async {
    bool isReg = registerMode;
    final userCtrl = TextEditingController();
    final emailCtrl = TextEditingController();
    final pwdCtrl = TextEditingController();
    bool submitting = false;
    String? errMsg;

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: AppTheme.bgSurface,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(20))),
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setModal) => Padding(
          padding: EdgeInsets.fromLTRB(20, 20, 20, MediaQuery.of(ctx).viewInsets.bottom + 24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Text(isReg ? '注册新会员' : '会员登录', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800)),
                  Spacer(),
                  TextButton(
                    onPressed: () => setModal(() {
                      isReg = !isReg;
                      errMsg = null;
                    }),
                    child: Text(isReg ? '已有账号去登录' : '没有账号？去注册'),
                  ),
                ],
              ),
              if (errMsg != null) ...[
                Container(
                  padding: EdgeInsets.all(10),
                  margin: EdgeInsets.only(bottom: 10),
                  decoration: BoxDecoration(
                    color: Colors.red.withValues(alpha: 0.16),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Text(errMsg!, style: TextStyle(color: Colors.redAccent, fontSize: 12.5)),
                ),
              ],
              TextField(
                controller: userCtrl,
                decoration: InputDecoration(hintText: isReg ? '用户名（2~32 位）' : '用户名或邮箱'),
              ),
              if (isReg) ...[
                SizedBox(height: 10),
                TextField(
                  controller: emailCtrl,
                  keyboardType: TextInputType.emailAddress,
                  decoration: InputDecoration(hintText: '邮箱（选填）'),
                ),
              ],
              SizedBox(height: 10),
              TextField(
                controller: pwdCtrl,
                obscureText: true,
                decoration: InputDecoration(hintText: '密码（至少 6 位）'),
              ),
              SizedBox(height: 16),
              FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: AppTheme.brand,
                  padding: EdgeInsets.symmetric(vertical: 13),
                ),
                onPressed: submitting
                    ? null
                    : () async {
                        if (userCtrl.text.trim().isEmpty || pwdCtrl.text.length < 6) {
                          setModal(() => errMsg = '请填写用户名和至少 6 位密码');
                          return;
                        }
                        setModal(() {
                          submitting = true;
                          errMsg = null;
                        });
                        try {
                          if (isReg) {
                            await widget.api.register(
                              username: userCtrl.text.trim(),
                              email: emailCtrl.text.trim(),
                              password: pwdCtrl.text,
                            );
                          } else {
                            await widget.api.login(userCtrl.text.trim(), pwdCtrl.text);
                          }
                          if (ctx.mounted) Navigator.pop(ctx);
                          await _refresh();
                        } catch (e) {
                          setModal(() {
                            submitting = false;
                            errMsg = e.toString();
                          });
                        }
                      },
                child: Text(submitting ? '提交中...' : (isReg ? '立即注册并登录' : '立即登录')),
              ),
            ],
          ),
        ),
      ),
    );
    userCtrl.dispose();
    emailCtrl.dispose();
    pwdCtrl.dispose();
  }

  Future<void> _checkin() async {
    try {
      final res = await widget.api.dailyCheckin();
      final pts = res['points_awarded'] ?? 10;
      await _refresh();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('签到成功！获得 +$pts 积分')));
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.toString())));
      }
    }
  }

  Future<void> _redeemDialog() async {
    final ctrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        backgroundColor: AppTheme.bgSurface,
        title: Text('兑换 VIP / 积分卡密'),
        content: TextField(controller: ctrl, decoration: InputDecoration(hintText: '输入卡密兑换码')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text('取消')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text('立即兑换')),
        ],
      ),
    );
    if (ok == true && ctrl.text.trim().isNotEmpty) {
      try {
        await widget.api.redeemCard(ctrl.text.trim());
        await _refresh();
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('卡密兑换成功！')));
        }
      } catch (e) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.toString())));
        }
      }
    }
    ctrl.dispose();
  }

  Future<void> _switchServerDialog() async {
    final ctrl = TextEditingController(text: widget.storage.baseUrl);
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        backgroundColor: AppTheme.bgSurface,
        title: Text('配置服务器站点地址'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('支持连接任意 OpenVOD CMS v2.0+ 站点：', style: TextStyle(color: AppTheme.textMuted, fontSize: 12.5)),
            SizedBox(height: 10),
            TextField(controller: ctrl, decoration: InputDecoration(hintText: 'https://lumavod.com')),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text('取消')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text('保存并刷新')),
        ],
      ),
    );
    if (ok == true && ctrl.text.trim().isNotEmpty) {
      await widget.storage.setBaseUrl(ctrl.text.trim());
      widget.onServerChanged();
      await _refresh();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('已切换至 ${widget.storage.baseUrl}')));
      }
    }
    ctrl.dispose();
  }

  Future<void> _checkUpdate() async {
    final cfg = await widget.api.getAppConfig();
    if (!mounted) return;
    if (cfg == null) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('未能获取版本信息，请稍后再试')));
      return;
    }
    if (AppConfig.isNewerVersion(cfg.latestVersion, AppConfig.appVersion)) {
      showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          backgroundColor: AppTheme.bgSurface,
          title: Text('发现新版本 v${cfg.latestVersion}'),
          content: Text(cfg.releaseNotes.isNotEmpty ? cfg.releaseNotes : '建议立即升级体验最新功能与修复。'),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: Text('稍后')),
            FilledButton(
              onPressed: () {
                Navigator.pop(ctx);
                final url = cfg.androidDownloadUrl.isNotEmpty
                    ? cfg.androidDownloadUrl
                    : '${widget.api.baseUrl}/app';
                launchUrl(Uri.parse(url), mode: LaunchMode.externalApplication);
              },
              child: Text('立即下载更新'),
            ),
          ],
        ),
      );
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('当前已是最新版本 (v${AppConfig.appVersion})')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text('我的影院')),
      body: RefreshIndicator(
        color: AppTheme.brand,
        onRefresh: _refresh,
        child: ListView(
          padding: EdgeInsets.fromLTRB(14, 6, 14, 28),
          children: [
            // Account Card
            Container(
              padding: EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: AppTheme.bgSurface,
                borderRadius: BorderRadius.circular(16),
                border: Border.all(color: AppTheme.borderSubtle),
              ),
              child: _loadingUser
                  ? Center(child: CircularProgressIndicator(color: AppTheme.brand))
                  : _user == null
                      ? Row(
                          children: [
                            CircleAvatar(
                              radius: 26,
                              backgroundColor: AppTheme.bgElevated,
                              child: Icon(Icons.person_outline_rounded, size: 28, color: AppTheme.textMuted),
                            ),
                            SizedBox(width: 14),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text('未登录账号', style: TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
                                  SizedBox(height: 3),
                                  Text('登录后云端同步收藏、历史与 VIP 权益', style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                                ],
                              ),
                            ),
                            FilledButton(
                              style: FilledButton.styleFrom(backgroundColor: AppTheme.brand),
                              onPressed: () => _openAuthSheet(registerMode: false),
                              child: Text('登录'),
                            ),
                          ],
                        )
                      : Column(
                          children: [
                            Row(
                              children: [
                                CircleAvatar(
                                  radius: 26,
                                  backgroundColor: AppTheme.brand,
                                  child: Text(
                                    _user!.username.substring(0, 1).toUpperCase(),
                                    style: TextStyle(color: Colors.white, fontSize: 20, fontWeight: FontWeight.w800),
                                  ),
                                ),
                                SizedBox(width: 14),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      Text(_user!.nickname, style: TextStyle(fontSize: 17, fontWeight: FontWeight.w800)),
                                      SizedBox(height: 3),
                                      Text(
                                        '${_user!.groupName} · 积分 ${_user!.points}',
                                        style: TextStyle(color: AppTheme.accentGold, fontSize: 12.5, fontWeight: FontWeight.w600),
                                      ),
                                    ],
                                  ),
                                ),
                                TextButton(
                                  onPressed: () async {
                                    await widget.storage.setToken('');
                                    await _refresh();
                                  },
                                  child: Text('退出', style: TextStyle(color: AppTheme.textMuted)),
                                ),
                              ],
                            ),
                            SizedBox(height: 14),
                            Row(
                              children: [
                                Expanded(
                                  child: OutlinedButton.icon(
                                    onPressed: _checkin,
                                    icon: Icon(Icons.event_available_rounded, size: 17),
                                    label: Text('每日签到'),
                                  ),
                                ),
                                SizedBox(width: 10),
                                Expanded(
                                  child: OutlinedButton.icon(
                                    onPressed: _redeemDialog,
                                    icon: Icon(Icons.confirmation_number_outlined, size: 17),
                                    label: Text('卡密兑换'),
                                  ),
                                ),
                              ],
                            ),
                          ],
                        ),
            ),

            SizedBox(height: 18),
            // Watch History Preview
            Row(
              children: [
                Text('最近观看 (${_watches.length})', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800)),
                Spacer(),
                if (_watches.isNotEmpty)
                  TextButton(
                    onPressed: () async {
                      await widget.storage.clearRecentWatches();
                      _refresh();
                    },
                    child: Text('清空', style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                  ),
              ],
            ),
            if (_watches.isEmpty)
              _emptyBox('还没有观看记录，快去首页挑一部大片吧')
            else
              ..._watches.take(5).map(
                (w) => ListTile(
                  contentPadding: EdgeInsets.symmetric(horizontal: 10, vertical: 2),
                  tileColor: AppTheme.bgSurface,
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                  leading: Icon(Icons.play_circle_outline_rounded, color: AppTheme.brand),
                  title: Text(w.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
                  subtitle: Text('${w.episodeTitle} · ${w.sourceName}', style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                  trailing: Icon(Icons.chevron_right_rounded, color: AppTheme.textMuted),
                  onTap: () => Navigator.of(context).push(
                    MaterialPageRoute(
                      builder: (_) => PlayerPage(
                        api: widget.api,
                        storage: widget.storage,
                        episodeId: w.episodeId,
                        videoSlug: w.videoSlug,
                        posterUrl: w.posterUrl,
                        initialPositionSec: w.progressSec,
                      ),
                    ),
                  ).then((_) => _refresh()),
                ),
              ),

            SizedBox(height: 18),
            Text('我的追剧收藏 (${_favs.length})', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800)),
            SizedBox(height: 8),
            if (_favs.isEmpty)
              _emptyBox('暂无收藏影片，在影片详情页点击书签图标即可收藏')
            else
              ..._favs.take(6).map(
                (f) => ListTile(
                  contentPadding: EdgeInsets.symmetric(horizontal: 10, vertical: 2),
                  leading: Icon(Icons.bookmark_rounded, color: AppTheme.accentGold),
                  title: Text(f.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
                  subtitle: Text(f.remarks.isNotEmpty ? f.remarks : '点击查看详情', style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                  trailing: Icon(Icons.chevron_right_rounded, color: AppTheme.textMuted),
                  onTap: () => Navigator.of(context).push(
                    MaterialPageRoute(
                      builder: (_) => VideoDetailPage(api: widget.api, storage: widget.storage, slug: f.slug),
                    ),
                  ).then((_) => _refresh()),
                ),
              ),

            SizedBox(height: 18),
            Text('系统与节点设置', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800)),
            SizedBox(height: 8),
            Card(
              child: Column(
                children: [
                  ListTile(
                    leading: Icon(Icons.dns_outlined, color: AppTheme.textSecondary),
                    title: Text('当前站点节点'),
                    subtitle: Text(widget.storage.baseUrl, style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                    trailing: Text('切换', style: TextStyle(color: AppTheme.brand, fontWeight: FontWeight.w600)),
                    onTap: _switchServerDialog,
                  ),
                  Divider(height: 1, color: AppTheme.borderSubtle),
                  ListTile(
                    leading: Icon(Icons.system_update_outlined, color: AppTheme.textSecondary),
                    title: Text('检查应用更新'),
                    subtitle: Text('当前版本 v${AppConfig.appVersion}', style: TextStyle(color: AppTheme.textMuted, fontSize: 12)),
                    trailing: Icon(Icons.chevron_right_rounded, color: AppTheme.textMuted),
                    onTap: _checkUpdate,
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _emptyBox(String msg) {
    return Container(
      padding: EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: AppTheme.bgSurface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: AppTheme.borderSubtle),
      ),
      child: Text(msg, textAlign: TextAlign.center, style: TextStyle(color: AppTheme.textMuted, fontSize: 12.5)),
    );
  }
}
