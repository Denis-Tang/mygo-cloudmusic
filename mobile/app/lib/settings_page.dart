import 'dart:math' as math;

import 'package:cupertino_ui/cupertino_ui.dart' hide Page;

import 'api.dart';
import 'cover.dart';
import 'library.dart';
import 'motion.dart';
import 'now_playing.dart';
import 'pages.dart';
import 'sheet.dart';

const _themes = {'system': '跟随系统', 'light': '浅色', 'dark': '深色'};
const _sizes = {512: '512 MB', 1024: '1 GB', 2048: '2 GB', 5120: '5 GB', 10240: '10 GB'};

/// The settings lie over whatever shows, the same upright and on its side,
/// and leave it as it was.
void showSettings() => showSheet<void>(root.currentContext!, (_) => const SettingsPage(), width: 600, form: true);

class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key});
  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  int? _kept;
  String _version = '';

  @override
  void initState() {
    super.initState();
    _weigh();
    settings.version().then((v) {
      if (mounted) setState(() => _version = v);
    }, onError: (_) {});
  }

  Future<void> _weigh() async {
    final n = await settings.songsKept().onError((_, _) => 0);
    if (mounted) setState(() => _kept = n);
  }

  @override
  Widget build(BuildContext context) {
    final next = Icon(CupertinoIcons.chevron_forward, size: 15, color: Look.of(context).faint);
    Widget toggle(String name, bool on, String key, String sub) => Line(
      name,
      sub: sub,
      trailing: Padding(
        padding: const EdgeInsets.only(left: 12),
        child: Semantics(
          label: name,
          child: CupertinoSwitch(value: on, activeTrackColor: Look.of(context).accent, onChanged: (v) => settings.set(key, v)),
        ),
      ),
    );
    Widget pick(String name, String value, VoidCallback go, {String? sub}) => Line(
      name,
      value: value,
      sub: sub,
      onTap: go,
      trailing: Padding(padding: const EdgeInsets.only(left: 6), child: next),
    );
    return ListenableBuilder(
      listenable: Listenable.merge([settings, session, player]),
      builder: (context, _) => Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const SheetTitle('设置'),
          Flexible(
            child: SingleChildScrollView(
              physics: const BouncingScrollPhysics(),
              padding: EdgeInsets.only(top: 8, bottom: MediaQuery.paddingOf(context).bottom + 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  _Group('账号', [
                    if (session.uid == null)
                      pick('扫码登录', '', showLogin)
                    else ...[
                      Line(session.nickname, leading: ClipOval(child: Cover(session.avatar, size: 40, radius: 0))),
                      Line('退出登录', danger: true, onTap: _leave),
                    ],
                  ]),
                  _Group('播放', [
                    pick('音质', levels[player.level] ?? '', () => showLevels(context)),
                    pick('定时关闭', sleepLeft(), chooseSleep),
                    toggle('歌词翻译', settings.translation, 'translation', '外语歌的歌词下面显示译文'),
                  ]),
                  _Group('外观', [
                    pick('深浅色', _themes[settings.theme] ?? '', () async {
                      final t = await choose(context, '深浅色', _themes, settings.theme);
                      if (t != null) settings.set('theme', t);
                    }),
                  ]),
                  _Group('每日推荐和私人 FM', [toggle('拦截 AI 歌曲', settings.byAI, 'byAI', '自动识别批量发歌的 AI 歌手'), toggle('过滤新发行的歌', settings.byDate, 'byDate', '不推荐 2026 年 2 月 27 日之后发行的歌')]),
                  _Group('其他应用', [toggle('允许其他应用点歌', settings.agents, 'agents', '设备上的 Agent 和自动化工具可以用链接放歌、切歌，不能改动你的账号')]),
                  _Group('存储', [
                    pick('歌曲缓存上限', _sizes[settings.cacheMB] ?? '${settings.cacheMB} MB', () async {
                      final n = await choose(context, '歌曲缓存上限', _sizes, settings.cacheMB, note: '听过的歌留在设备上，再听不用等，也不耗流量。满了会先清掉最久没听的');
                      if (n == null) return;
                      settings.set('cacheMB', n);
                      await Future<void>.delayed(const Duration(milliseconds: 500));
                      _weigh();
                    }),
                    Line('清空歌曲缓存', value: _kept == null ? '' : '${(_kept! / 1048576).toStringAsFixed(_kept! < 10485760 ? 1 : 0)} MB', danger: true, onTap: _forget),
                  ]),
                  if (_version.isNotEmpty) _Group('关于', [Line('版本', value: _version)]),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Future<void> _leave() async {
    if (!await sure(context, '退出登录？', '缓存的歌还在，歌单和红心下次登录会回来。', '退出登录')) return;
    session.logout().catchError((Object e) => say('$e'));
  }

  Future<void> _forget() async {
    if (!await sure(context, '清空歌曲缓存？', '听过的歌下次播放要重新加载。', '清空')) return;
    await settings.forgetSongs();
    await _weigh();
    say('缓存已清空');
  }
}

class _Group extends StatelessWidget {
  const _Group(this.name, this.lines);
  final String name;
  final List<Widget> lines;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 6, 20, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
            child: Text(name, style: TextStyle(color: look.faint, fontSize: 14)),
          ),
          Container(
            decoration: ShapeDecoration(color: look.dark ? const Color(0xFF29292D) : look.bg, shape: corners(radiusCard)),
            child: Column(
              children: [
                for (var i = 0; i < lines.length; i++) ...[
                  if (i > 0)
                    Container(
                      height: 1 / math.max(1, MediaQuery.devicePixelRatioOf(context)),
                      margin: const EdgeInsets.only(left: 20),
                      color: look.dark ? const Color(0x24FFFFFF) : const Color(0x1F000000),
                    ),
                  lines[i],
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}
