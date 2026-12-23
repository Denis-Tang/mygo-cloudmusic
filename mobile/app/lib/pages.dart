import 'dart:async';
import 'dart:math' as math;

import 'package:cupertino_ui/cupertino_ui.dart';

import 'api.dart';
import 'cover.dart';
import 'motion.dart';

/// Room the bars over the page's bottom take.
class BarRoom extends InheritedWidget {
  const BarRoom({super.key, required this.bottom, required super.child});
  final double bottom;
  static double of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<BarRoom>()?.bottom ?? 0;
  @override
  bool updateShouldNotify(BarRoom old) => old.bottom != bottom;
}

/// A page with Apple's large title, which shrinks into the bar as it scrolls.
class Page extends StatelessWidget {
  const Page({super.key, required this.title, required this.slivers, this.trailing, this.onRefresh});
  final String title;
  final List<Widget> slivers;
  final Widget? trailing;
  final Future<void> Function()? onRefresh;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return CupertinoPageScaffold(
      backgroundColor: look.bg,
      child: CustomScrollView(
        physics: const BouncingScrollPhysics(parent: AlwaysScrollableScrollPhysics()),
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        slivers: [
          CupertinoSliverNavigationBar(
            largeTitle: Text(title, maxLines: 1, overflow: TextOverflow.ellipsis),
            trailing: trailing,
            backgroundColor: look.bg.withValues(alpha: 0.8),
            border: null,
            transitionBetweenRoutes: false,
          ),
          if (onRefresh != null) CupertinoSliverRefreshControl(onRefresh: onRefresh),
          ...slivers,
          SliverToBoxAdapter(child: SizedBox(height: BarRoom.of(context) + 20)),
        ],
      ),
    );
  }
}

/// Loads once, and again when asked, keeping what it had meanwhile.
class Loader<T> extends ChangeNotifier {
  Loader(this._load);
  final Future<T> Function() _load;
  T? data;
  String? error;
  int _run = 0;

  Future<void> load() async {
    final run = ++_run;
    error = null;
    if (data == null) notifyListeners();
    try {
      final got = await _load();
      if (run != _run) return;
      data = got;
    } on KernelError catch (e) {
      if (run != _run) return;
      error = e.message;
    }
    notifyListeners();
  }
}

class Message extends StatelessWidget {
  const Message(this.text, {super.key, this.action, this.onTap});
  final String text;
  final String? action;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 36, horizontal: 24),
      child: Column(
        children: [
          Text(
            text,
            textAlign: TextAlign.center,
            style: TextStyle(color: look.muted, fontSize: 16),
          ),
          if (action != null) ...[const SizedBox(height: 16), PillButton(action!, onTap: onTap)],
        ],
      ),
    );
  }
}

class PillButton extends StatelessWidget {
  const PillButton(this.text, {super.key, required this.onTap, this.icon, this.quiet = false});
  final String text;
  final IconData? icon;
  final VoidCallback? onTap;
  final bool quiet;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    final ink = quiet ? look.accent : const Color(0xFFFFFFFF);
    return Pressable(
      label: text,
      onTap: onTap,
      haptic: true,
      child: Container(
        height: 46,
        padding: const EdgeInsets.symmetric(horizontal: 22),
        decoration: ShapeDecoration(color: quiet ? look.press : look.accent, shape: corners(14)),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            if (icon != null) ...[Icon(icon, size: 18, color: ink), const SizedBox(width: 8)],
            Text(
              text,
              style: TextStyle(color: ink, fontSize: 16, fontWeight: FontWeight.w600),
            ),
          ],
        ),
      ),
    );
  }
}

Widget loading() => const SliverToBoxAdapter(
  child: Padding(padding: EdgeInsets.all(48), child: CupertinoActivityIndicator()),
);

class TrackRow extends StatelessWidget {
  const TrackRow(this.tracks, this.i, {super.key, this.numbered = false});
  final List<Track> tracks;
  final int i;
  final bool numbered;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context), t = tracks[i];
    return ListenableBuilder(
      listenable: player,
      builder: (_, _) {
        final on = player.track?.id == t.id;
        return Pressable(
          label: '${t.name}，${t.artist}',
          selected: on,
          scale: 0.98,
          onTap: () {
            FocusManager.instance.primaryFocus?.unfocus();
            on ? player.toggle() : player.play(tracks, i);
          },
          child: Opacity(
            opacity: t.playable ? 1 : 0.42,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 20),
              child: Row(
                children: [
                  if (numbered)
                    SizedBox(
                      width: 30,
                      child: Text('${i + 1}', style: TextStyle(color: on ? look.accent : look.faint, fontSize: 15)),
                    ),
                  Cover(t.cover, size: 46, radius: radiusTile),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          t.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(color: on ? look.accent : look.text, fontSize: 16, fontWeight: FontWeight.w500),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          t.album.isEmpty ? t.artist : '${t.artist} · ${t.album}',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(color: look.faint, fontSize: 13),
                        ),
                      ],
                    ),
                  ),
                  if (on) Icon(player.playing ? CupertinoIcons.speaker_2_fill : CupertinoIcons.pause_fill, size: 16, color: look.accent),
                ],
              ),
            ),
          ),
        );
      },
    );
  }
}

Widget trackList(List<Track> tracks, {bool numbered = false}) => SliverFixedExtentList.builder(
  itemExtent: 64,
  itemCount: tracks.length,
  itemBuilder: (_, i) => TrackRow(tracks, i, numbered: numbered),
);

Widget playlistGrid(List<Playlist> lists) => SliverPadding(
  padding: const EdgeInsets.symmetric(horizontal: 20),
  sliver: SliverLayoutBuilder(
    builder: (context, box) {
      final n = math.max(2, (box.crossAxisExtent / 190).floor());
      final w = (box.crossAxisExtent - 16 * (n - 1)) / n;
      final line = MediaQuery.textScalerOf(context).scale(14) * 1.3 * 2;
      return SliverGrid.builder(
        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(crossAxisCount: n, mainAxisSpacing: 18, crossAxisSpacing: 16, mainAxisExtent: w + 10 + line),
        itemCount: lists.length,
        itemBuilder: (context, i) {
          final p = lists[i], look = Look.of(context);
          return Pressable(
            label: p.name,
            onTap: () => Navigator.push(context, CupertinoPageRoute(builder: (_) => PlaylistPage(p))),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Cover(p.cover, size: w),
                const SizedBox(height: 8),
                Text(
                  p.name,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: look.text, fontSize: 14, height: 1.3),
                ),
              ],
            ),
          );
        },
      );
    },
  ),
);

Widget heading(BuildContext context, String text) => SliverToBoxAdapter(
  child: Padding(
    padding: const EdgeInsets.fromLTRB(20, 28, 20, 14),
    child: Text(
      text,
      style: TextStyle(color: Look.of(context).text, fontSize: 22, fontWeight: FontWeight.w700),
    ),
  ),
);

class HomePage extends StatefulWidget {
  const HomePage({super.key});
  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  final daily = Loader(() async => tracksOf(await kernel('daily', {'byDate': true, 'byAI': true})));
  final lists = Loader(() async => playlistsOf(await kernel(session.uid == null ? 'featured' : 'recommend', {'limit': 12})));
  int? _uid = -1;

  @override
  void initState() {
    super.initState();
    session.addListener(_reload);
    _reload();
  }

  void _reload() {
    if (!session.ready || _uid == session.uid) return;
    _uid = session.uid;
    daily.data = null;
    lists.data = null;
    _load();
  }

  Future<void> _load() => Future.wait([daily.load(), lists.load()]);

  @override
  void dispose() {
    session.removeListener(_reload);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([daily, lists, session]),
    builder: (context, _) => Page(
      title: '为你推荐',
      onRefresh: _load,
      slivers: [
        SliverToBoxAdapter(child: DailyCard(daily)),
        heading(context, '推荐歌单'),
        if (lists.data != null)
          playlistGrid(lists.data!)
        else if (lists.error != null)
          SliverToBoxAdapter(
            child: Message(lists.error!, action: '再试一次', onTap: lists.load),
          )
        else
          loading(),
      ],
    ),
  );
}

/// The day's songs: a record half out of its sleeve, in its cover's color.
class DailyCard extends StatelessWidget {
  const DailyCard(this.daily, {super.key});
  final Loader<List<Track>> daily;

  @override
  Widget build(BuildContext context) {
    final songs = daily.data ?? const <Track>[];
    final cover = songs.isEmpty ? '' : songs.first.cover;
    final now = DateTime.now();
    const white = Color(0xFFFFFFFF), soft = Color(0xB3FFFFFF);
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 6, 20, 0),
      child: FutureBuilder<Color>(
        future: cover.isEmpty ? null : tintOf(cover),
        initialData: const Color(0xFF3A3A44),
        builder: (context, tint) => LayoutBuilder(
          builder: (context, box) {
            // Larger text makes the card taller, not its cover.
            final art = box.maxWidth > 560 ? 184.0 : 132.0;
            final h = art + 36 + math.max(0, MediaQuery.textScalerOf(context).scale(74) - 74);
            return Pressable(
              label: '每日推荐',
              group: true,
              scale: 0.98,
              onTap: songs.isEmpty ? (daily.error == null ? null : daily.load) : () => Navigator.push(context, CupertinoPageRoute(builder: (_) => DailyPage(songs))),
              child: AnimatedContainer(
                duration: const Duration(milliseconds: 420),
                height: h,
                clipBehavior: Clip.antiAlias,
                decoration: ShapeDecoration(color: tint.data, shape: corners(radiusPanel)),
                child: Stack(
                  children: [
                    Positioned(
                      right: 18 - art * 0.02,
                      top: (h - art) / 2,
                      child: Disc(cover, size: art),
                    ),
                    Positioned(
                      right: 18 + art * 0.42,
                      top: (h - art) / 2,
                      child: Cover(cover, size: art),
                    ),
                    Positioned(
                      left: 20,
                      top: 18,
                      bottom: 18,
                      width: math.max(90, box.maxWidth - art * 1.42 - 52),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${now.month}月${now.day}日', style: const TextStyle(color: soft, fontSize: 14)),
                          const SizedBox(height: 4),
                          const FittedBox(
                            child: Text(
                              '每日推荐',
                              style: TextStyle(color: white, fontSize: 26, fontWeight: FontWeight.w700),
                            ),
                          ),
                          const SizedBox(height: 4),
                          Text(
                            daily.error ?? (daily.data == null ? '正在为你挑歌…' : '${songs.length} 首 · 无 AI 歌曲'),
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(color: soft, fontSize: 13),
                          ),
                          const Spacer(),
                          if (songs.isNotEmpty)
                            Pressable(
                              label: '播放每日推荐',
                              haptic: true,
                              scale: 0.88,
                              onTap: () => player.play(songs, 0),
                              child: Container(
                                width: 46,
                                height: 46,
                                decoration: const BoxDecoration(color: white, shape: BoxShape.circle),
                                child: const Icon(CupertinoIcons.play_fill, color: Color(0xFF1D1D1F), size: 20),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}

class Disc extends StatelessWidget {
  const Disc(this.cover, {super.key, required this.size});
  final String cover;
  final double size;

  @override
  Widget build(BuildContext context) => SizedBox.square(
    dimension: size,
    child: CustomPaint(
      painter: const _Vinyl(),
      child: Center(
        child: ClipOval(child: Cover(cover, size: size * 0.4, radius: 0)),
      ),
    ),
  );
}

class _Vinyl extends CustomPainter {
  const _Vinyl();
  @override
  void paint(Canvas canvas, Size size) {
    final c = size.center(Offset.zero), r = size.width / 2;
    canvas.drawCircle(c, r, Paint()..color = const Color(0xFF111113));
    final groove = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 0.7
      ..color = const Color(0x1FFFFFFF);
    for (var k = 0.5; k < 0.97; k += 0.055) {
      canvas.drawCircle(c, r * k, groove);
    }
    // The light on it, in thin wedges: a sweep gradient breaks up on some
    // phones' GPUs.
    const wedges = 24, spread = 0.9;
    final light = Paint()..isAntiAlias = false;
    for (final middle in const [-0.8, -0.8 + math.pi]) {
      for (var i = 0; i < wedges; i++) {
        final x = (i + 0.5) / wedges;
        light.color = Color.fromRGBO(255, 255, 255, 0.15 * math.pow(math.sin(x * math.pi), 2));
        canvas.drawArc(Rect.fromCircle(center: c, radius: r - 0.5), middle + (i / wedges - 0.5) * spread, spread / wedges, true, light);
      }
    }
  }

  @override
  bool shouldRepaint(_Vinyl old) => false;
}

Widget playButtons(List<Track> tracks) => SliverToBoxAdapter(
  child: Padding(
    padding: const EdgeInsets.fromLTRB(20, 4, 20, 14),
    child: Row(
      children: [
        Expanded(
          child: PillButton('播放', icon: CupertinoIcons.play_fill, onTap: tracks.isEmpty ? null : () => player.play(tracks, 0)),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: PillButton(
            '随机播放',
            icon: CupertinoIcons.shuffle,
            quiet: true,
            onTap: tracks.isEmpty
                ? null
                : () {
                    final open = [
                      for (var i = 0; i < tracks.length; i++)
                        if (tracks[i].playable) i,
                    ];
                    player.play(tracks, open.isEmpty ? 0 : open[math.Random().nextInt(open.length)], shuffled: true);
                  },
          ),
        ),
      ],
    ),
  ),
);

class DailyPage extends StatelessWidget {
  const DailyPage(this.songs, {super.key});
  final List<Track> songs;
  @override
  Widget build(BuildContext context) => Page(title: '每日推荐', slivers: [playButtons(songs), trackList(songs, numbered: true)]);
}

class PlaylistPage extends StatefulWidget {
  const PlaylistPage(this.playlist, {super.key});
  final Playlist playlist;
  @override
  State<PlaylistPage> createState() => _PlaylistPageState();
}

class _PlaylistPageState extends State<PlaylistPage> {
  late final songs = Loader(() async => tracksOf((await kernel('playlist', {'id': widget.playlist.id}))['tracks']))..load();

  @override
  Widget build(BuildContext context) {
    final p = widget.playlist, look = Look.of(context);
    final side = math.min(220.0, MediaQuery.sizeOf(context).width * 0.5);
    return ListenableBuilder(
      listenable: songs,
      builder: (context, _) => Page(
        title: p.name,
        slivers: [
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 8, 20, 16),
              child: Column(
                children: [
                  Cover(p.cover, size: side, radius: radiusCard),
                  const SizedBox(height: 12),
                  Text([if (p.creator.isNotEmpty) p.creator, '${p.count} 首'].join(' · '), style: TextStyle(color: look.faint, fontSize: 14)),
                ],
              ),
            ),
          ),
          if (songs.data != null) ...[
            playButtons(songs.data!),
            trackList(songs.data!, numbered: true),
          ] else if (songs.error != null)
            SliverToBoxAdapter(
              child: Message(songs.error!, action: '再试一次', onTap: songs.load),
            )
          else
            loading(),
        ],
      ),
    );
  }
}

class SearchPage extends StatefulWidget {
  const SearchPage({super.key});
  @override
  State<SearchPage> createState() => _SearchPageState();
}

class _SearchPageState extends State<SearchPage> {
  Timer? _wait;
  Loader<List<Track>>? _found;
  String _query = '';

  void _search(String q, {bool now = false}) {
    q = q.trim();
    _wait?.cancel();
    if (q == _query && !now) return;
    if (q.isEmpty) return setState(() => _found = null);
    _wait = Timer(Duration(milliseconds: now ? 0 : 450), () {
      _query = q;
      setState(() => _found = Loader(() async => tracksOf(await kernel('search', {'query': q})))..load());
    });
  }

  @override
  void dispose() {
    _wait?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context), f = _found;
    return ListenableBuilder(
      listenable: f ?? ChangeNotifier(),
      builder: (context, _) => Page(
        title: '搜索',
        slivers: [
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 12),
              child: CupertinoSearchTextField(
                placeholder: '歌曲、歌手、专辑',
                style: TextStyle(color: look.text, fontSize: 17),
                onChanged: _search,
                onSubmitted: (q) => _search(q, now: true),
              ),
            ),
          ),
          if (f == null)
            const SliverToBoxAdapter(child: Message('想听什么，搜搜看'))
          else if (f.data != null)
            f.data!.isEmpty ? const SliverToBoxAdapter(child: Message('没有找到相关的歌')) : trackList(f.data!)
          else if (f.error != null)
            SliverToBoxAdapter(
              child: Message(f.error!, action: '再试一次', onTap: f.load),
            )
          else
            loading(),
        ],
      ),
    );
  }
}

class MinePage extends StatefulWidget {
  const MinePage({super.key});
  @override
  State<MinePage> createState() => _MinePageState();
}

class _MinePageState extends State<MinePage> {
  final lists = Loader(() async => playlistsOf(await kernel('mine', {'id': session.uid})));
  int? _uid;

  @override
  void initState() {
    super.initState();
    session.addListener(_reload);
    _reload();
  }

  void _reload() {
    if (_uid == session.uid) return;
    _uid = session.uid;
    lists.data = null;
    if (_uid != null) lists.load();
  }

  @override
  void dispose() {
    session.removeListener(_reload);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([session, lists]),
    builder: (context, _) => Page(
      title: '我的歌单',
      trailing: session.uid == null ? null : IconTap(CupertinoIcons.person_crop_circle, label: '账号', onTap: () => _account(context), color: Look.of(context).accent),
      onRefresh: session.uid == null ? null : lists.load,
      slivers: [
        if (session.uid == null)
          SliverToBoxAdapter(
            child: Message('登录后，你的歌单和喜欢的歌都会在这里', action: '扫码登录', onTap: () => showLogin(context)),
          )
        else if (lists.data != null)
          playlistGrid(lists.data!)
        else if (lists.error != null)
          SliverToBoxAdapter(
            child: Message(lists.error!, action: '再试一次', onTap: lists.load),
          )
        else
          loading(),
      ],
    ),
  );

  void _account(BuildContext context) => showCupertinoModalPopup<void>(
    context: context,
    builder: (context) => sheetWidth(
      CupertinoActionSheet(
        title: Text(session.nickname),
        actions: [
          CupertinoActionSheetAction(
            isDestructiveAction: true,
            onPressed: () {
              Navigator.pop(context);
              session.logout().catchError((_) {});
            },
            child: const Text('退出登录'),
          ),
        ],
        cancelButton: CupertinoActionSheetAction(onPressed: () => Navigator.pop(context), child: const Text('取消')),
      ),
    ),
  );
}

void showLogin(BuildContext context) => showCupertinoModalPopup<void>(context: context, builder: (_) => const LoginSheet());

class LoginSheet extends StatefulWidget {
  const LoginSheet({super.key});
  @override
  State<LoginSheet> createState() => _LoginSheetState();
}

class _LoginSheetState extends State<LoginSheet> {
  List<String>? _rows;
  String _says = '正在准备二维码…';
  bool _over = false;
  Timer? _poll;

  @override
  void initState() {
    super.initState();
    _start();
  }

  Future<void> _start() async {
    setState(() {
      _rows = null;
      _over = false;
      _says = '正在准备二维码…';
    });
    try {
      final r = await kernel('qrStart');
      if (!mounted) return;
      setState(() {
        _rows = [for (final x in r['rows']) x as String];
        _says = '用另一台设备上的网易云音乐扫一扫';
      });
      _next(r['key'], 0);
    } on KernelError catch (e) {
      _end(e.message);
    }
  }

  void _end(String says) {
    if (!mounted) return;
    setState(() {
      _says = says;
      _over = true;
    });
  }

  /// Asks every 3 seconds, as the desktop does, for the five minutes a code lasts.
  void _next(String key, int tries) {
    _poll = Timer(const Duration(seconds: 3), () async {
      try {
        final r = await kernel('qrCheck', {'key': key});
        if (!mounted) return;
        switch (r['code']) {
          case 803:
            await session.load();
            if (mounted) Navigator.pop(context);
            return;
          case 802:
            setState(() => _says = '扫到了，请在那台设备上点确认');
          case 800:
            return _end('二维码过期了，换一张吧');
          case 801:
            break;
          default:
            return _end(r['message'] ?? '登录没有成功');
        }
      } on KernelError {
        // One poll lost to the network: the next asks again.
      }
      if (!mounted) return;
      if (tries >= 100) return _end('二维码过期了，换一张吧');
      _next(key, tries + 1);
    });
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context), size = MediaQuery.sizeOf(context);
    final side = math.min(260.0, size.shortestSide * 0.62);
    return Container(
      width: math.min(size.width, 460),
      decoration: ShapeDecoration(
        color: look.panel,
        shape: const RoundedSuperellipseBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(radiusPanel))),
      ),
      padding: EdgeInsets.fromLTRB(24, 16, 24, 28 + MediaQuery.paddingOf(context).bottom),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  '扫码登录',
                  style: TextStyle(color: look.text, fontSize: 20, fontWeight: FontWeight.w700),
                ),
              ),
              IconTap(CupertinoIcons.xmark, label: '关闭', size: 18, color: look.muted, onTap: () => Navigator.pop(context)),
            ],
          ),
          const SizedBox(height: 12),
          Container(
            width: side,
            height: side,
            padding: const EdgeInsets.all(18),
            decoration: ShapeDecoration(color: const Color(0xFFFFFFFF), shape: corners(radiusCard)),
            child: _rows == null
                ? const Center(child: CupertinoActivityIndicator(color: Color(0xFF515769)))
                : Opacity(
                    opacity: _over ? 0.12 : 1,
                    child: Semantics(
                      label: '登录二维码',
                      child: CustomPaint(painter: _Qr(_rows!)),
                    ),
                  ),
          ),
          const SizedBox(height: 18),
          Text(
            _says,
            textAlign: TextAlign.center,
            style: TextStyle(color: look.muted, fontSize: 15),
          ),
          if (_over) ...[const SizedBox(height: 14), PillButton('换一张', onTap: _start)],
        ],
      ),
    );
  }
}

class _Qr extends CustomPainter {
  const _Qr(this.rows);
  final List<String> rows;
  @override
  void paint(Canvas canvas, Size size) {
    final d = size.width / rows.length;
    final ink = Paint()
      ..color = const Color(0xFF111113)
      ..isAntiAlias = false;
    for (var y = 0; y < rows.length; y++) {
      for (var x = 0; x < rows[y].length; x++) {
        if (rows[y][x] == '1') canvas.drawRect(Rect.fromLTWH(x * d, y * d, d + 0.5, d + 0.5), ink);
      }
    }
  }

  @override
  bool shouldRepaint(_Qr old) => old.rows != rows;
}
