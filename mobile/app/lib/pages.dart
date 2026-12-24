import 'dart:async';
import 'dart:math' as math;

import 'package:cupertino_ui/cupertino_ui.dart';

import 'api.dart';
import 'cover.dart';
import 'library.dart';
import 'motion.dart';
import 'settings_page.dart';
import 'sheet.dart';

/// Room the bars over the page's bottom take.
class BarRoom extends InheritedWidget {
  const BarRoom({super.key, required this.bottom, required this.sidebar, this.unfold, required super.child});
  final double bottom;

  /// Whether the sidebar shows, which has the settings.
  final bool sidebar;

  /// Brings the folded sidebar back.
  final VoidCallback? unfold;

  static BarRoom? at(BuildContext context) => context.dependOnInheritedWidgetOfExactType<BarRoom>();
  static double of(BuildContext context) => at(context)?.bottom ?? 0;
  @override
  bool updateShouldNotify(BarRoom old) => old.bottom != bottom || old.sidebar != sidebar || (old.unfold == null) != (unfold == null);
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
    final look = Look.of(context), unfold = BarRoom.at(context)?.unfold;
    return CupertinoPageScaffold(
      backgroundColor: look.bg,
      child: CustomScrollView(
        physics: const BouncingScrollPhysics(parent: AlwaysScrollableScrollPhysics()),
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        // Rows are made well before they show.
        scrollCacheExtent: const ScrollCacheExtent.pixels(500),
        slivers: [
          CupertinoSliverNavigationBar(
            leading: unfold == null
                ? null
                : Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      if (Navigator.canPop(context)) IconTap(CupertinoIcons.back, label: '返回', size: 26, color: look.accent, onTap: () => Navigator.maybePop(context)),
                      IconTap(CupertinoIcons.sidebar_left, label: '展开侧栏', size: 21, color: look.muted, onTap: unfold),
                    ],
                  ),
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

  /// Forgets what it had, and what is on its way.
  void clear() {
    _run++;
    data = null;
    error = null;
  }

  void changed() => notifyListeners();

  /// Has [now] at once, over what is on its way.
  void put(T now) {
    _run++;
    data = now;
    notifyListeners();
  }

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

Widget loading() => const SliverToBoxAdapter(
  child: Padding(padding: EdgeInsets.all(48), child: CupertinoActivityIndicator()),
);

class TrackRow extends StatelessWidget {
  const TrackRow(this.tracks, this.i, {super.key, this.numbered = false, this.from, this.onRemoved});
  final List<Track> tracks;

  /// The listener's playlist the songs are in, to take them out of.
  final Playlist? from;
  final void Function(Track)? onRemoved;
  final int i;
  final bool numbered;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context), t = tracks[i];
    return ListenableBuilder(
      listenable: player,
      builder: (_, _) {
        final on = player.track?.id == t.id;
        void more() => showSong(t, from: from, onRemoved: onRemoved);
        final row = Pressable(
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
              padding: const EdgeInsets.only(left: 20),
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
        return GestureDetector(
          excludeFromSemantics: true,
          onLongPress: more,
          child: Row(
            children: [
              Expanded(child: row),
              IconTap(CupertinoIcons.ellipsis, label: '${t.name}的更多操作', size: 19, color: look.faint, onTap: more),
              const SizedBox(width: 8),
            ],
          ),
        );
      },
    );
  }
}

Widget trackList(List<Track> tracks, {bool numbered = false, Playlist? from, void Function(Track)? onRemoved}) => SliverFixedExtentList.builder(
  itemExtent: 64,
  itemCount: tracks.length,
  itemBuilder: (_, i) => TrackRow(tracks, i, numbered: numbered, from: from, onRemoved: onRemoved),
);

void open(BuildContext context, Widget page) => Navigator.push(context, CupertinoPageRoute(builder: (_) => page));

/// A picture with its name, that opens a page.
class Tile {
  const Tile(this.cover, this.name, this.sub, this.page, {this.round = false});
  final String cover, name, sub;
  final Widget page;
  final bool round;
}

List<Tile> playlistTiles(List<Playlist> lists) => [for (final p in lists) Tile(p.cover, p.name, '', PlaylistPage(p))];
List<Tile> albumTiles(List<Album> albums, {bool dated = false}) => [for (final a in albums) Tile(a.cover, a.name, dated && a.at.year > 1970 ? '${a.at.year}' : a.artist, AlbumPage(a))];
List<Tile> artistTiles(List<Artist> artists) => [for (final a in artists) Tile(a.cover, a.name, '', ArtistPage(a), round: true)];

Widget grid(List<Tile> tiles) => SliverPadding(
  padding: const EdgeInsets.symmetric(horizontal: 20),
  sliver: SliverLayoutBuilder(
    builder: (context, box) {
      final n = math.max(2, (box.crossAxisExtent / 190).floor());
      final w = (box.crossAxisExtent - 16 * (n - 1)) / n;
      final subs = tiles.any((t) => t.sub.isNotEmpty);
      final text = MediaQuery.textScalerOf(context);
      final lines = subs ? text.scale(14) * 1.3 + text.scale(13) * 1.3 + 2 : text.scale(14) * 1.3 * 2;
      return SliverGrid.builder(
        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(crossAxisCount: n, mainAxisSpacing: 18, crossAxisSpacing: 16, mainAxisExtent: w + 10 + lines),
        itemCount: tiles.length,
        itemBuilder: (context, i) {
          final t = tiles[i], look = Look.of(context);
          // Once a row, for the two after it and the two before.
          if (i % n == 0) readyCovers(context, [for (final near in tiles.skip(math.max(0, i - n * 2)).take(n * 5)) near.cover], w);
          return Pressable(
            label: t.sub.isEmpty ? t.name : '${t.name}，${t.sub}',
            onTap: () => open(context, t.page),
            child: Column(
              crossAxisAlignment: t.round ? CrossAxisAlignment.center : CrossAxisAlignment.start,
              children: [
                t.round ? ClipOval(child: Cover(t.cover, size: w, radius: 0)) : Cover(t.cover, size: w),
                const SizedBox(height: 8),
                Text(
                  t.name,
                  maxLines: subs ? 1 : 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: look.text, fontSize: 14, height: 1.3),
                ),
                if (t.sub.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Text(
                      t.sub,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(color: look.faint, fontSize: 13, height: 1.3),
                    ),
                  ),
              ],
            ),
          );
        },
      );
    },
  ),
);

Widget heading(BuildContext context, String text, {int? count, Widget? trailing}) => SliverToBoxAdapter(
  child: Heading(text, count: count, trailing: trailing),
);

class Heading extends StatelessWidget {
  const Heading(this.text, {super.key, this.count, this.trailing});
  final String text;
  final int? count;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return Padding(
      padding: EdgeInsets.fromLTRB(20, 22, trailing == null ? 20 : 8, 8),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 44),
        child: Row(
          children: [
            Expanded(
              child: Text.rich(
                TextSpan(
                  text: text,
                  children: [
                    if (count != null)
                      TextSpan(
                        text: '  $count',
                        style: TextStyle(color: look.faint, fontSize: 17, fontWeight: FontWeight.w500),
                      ),
                  ],
                ),
                style: TextStyle(color: look.text, fontSize: 22, fontWeight: FontWeight.w700),
              ),
            ),
            ?trailing,
          ],
        ),
      ),
    );
  }
}

/// What a loader has, or how it stands.
Widget loaded<T>(Loader<T> from, Widget Function(T) show) => from.data != null
    ? show(from.data as T)
    : from.error != null
    ? SliverToBoxAdapter(
        child: Message(from.error!, action: '再试一次', onTap: from.load),
      )
    : loading();

/// The way to the settings where no sidebar has it: there is one at a time.
Widget? settingsButton(BuildContext context) => BarRoom.at(context)?.sidebar ?? false ? null : IconTap(CupertinoIcons.gear, label: '设置', color: Look.of(context).accent, onTap: showSettings);

class HomePage extends StatefulWidget {
  const HomePage({super.key});
  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  final daily = Loader(() async => tracksOf(await kernel('daily', {'byDate': settings.byDate, 'byAI': settings.byAI})));
  final lists = Loader(() async => playlistsOf(await kernel(session.uid == null ? 'featured' : 'recommend', {'limit': 12})));
  int? _uid = -1;
  Object? _filters;

  @override
  void initState() {
    super.initState();
    session.addListener(_reload);
    settings.addListener(_refilter);
    _filters = (settings.byDate, settings.byAI);
    _reload();
  }

  void _refilter() {
    final now = (settings.byDate, settings.byAI);
    if (now == _filters) return;
    _filters = now;
    daily.data = null;
    daily.load();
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
    settings.removeListener(_refilter);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([daily, lists, session]),
    builder: (context, _) => Page(
      title: '为你推荐',
      trailing: settingsButton(context),
      onRefresh: _load,
      slivers: [
        SliverToBoxAdapter(child: DailyCard(daily)),
        if (session.uid != null) const SliverToBoxAdapter(child: RadioCard()),
        heading(context, '推荐歌单'),
        loaded(lists, (l) => grid(playlistTiles(l))),
      ],
    ),
  );
}

/// The personal radio, which goes on by itself.
class RadioCard extends StatefulWidget {
  const RadioCard({super.key});
  @override
  State<RadioCard> createState() => _RadioCardState();
}

class _RadioCardState extends State<RadioCard> {
  bool _wait = false;

  Future<void> _tap() async {
    if (player.radio && player.track != null) return player.toggle();
    if (_wait) return;
    setState(() => _wait = true);
    try {
      final songs = tracksOf(await kernel('fm', {'byDate': settings.byDate, 'byAI': settings.byAI}));
      player.play(songs, 0, radio: true);
    } on KernelError catch (e) {
      say(e.message);
    }
    if (mounted) setState(() => _wait = false);
  }

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return ListenableBuilder(
      listenable: player,
      builder: (_, _) {
        final on = player.radio && player.track != null;
        return Padding(
          padding: const EdgeInsets.fromLTRB(20, 14, 20, 0),
          child: Pressable(
            label: on && player.playing ? '暂停私人 FM' : '播放私人 FM',
            scale: 0.98,
            haptic: true,
            onTap: _tap,
            child: Container(
              height: 72,
              padding: const EdgeInsets.symmetric(horizontal: 18),
              decoration: ShapeDecoration(color: look.panel, shape: corners(radiusCard)),
              child: Row(
                children: [
                  Icon(CupertinoIcons.dot_radiowaves_left_right, size: 26, color: look.accent),
                  const SizedBox(width: 16),
                  Expanded(
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '私人 FM',
                          style: TextStyle(color: look.text, fontSize: 17, fontWeight: FontWeight.w600),
                        ),
                        Text(
                          on ? '${player.track!.name} · ${player.track!.artist}' : '按你的口味一直放下去',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(color: look.faint, fontSize: 13),
                        ),
                      ],
                    ),
                  ),
                  _wait ? const CupertinoActivityIndicator() : Icon(on && player.playing ? CupertinoIcons.pause_fill : CupertinoIcons.play_fill, size: 22, color: look.accent),
                ],
              ),
            ),
          ),
        );
      },
    );
  }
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
                            daily.error ?? (daily.data == null ? '正在为你挑歌…' : '${songs.length} 首${settings.byAI ? ' · 无 AI 歌曲' : ''}'),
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

class SearchPage extends StatefulWidget {
  const SearchPage({super.key});
  @override
  State<SearchPage> createState() => _SearchPageState();
}

class _SearchPageState extends State<SearchPage> {
  Timer? _wait;
  Loader<Object>? _found;
  String _query = '', _kind = 'song';

  static const _kinds = {'song': '歌曲', 'playlist': '歌单', 'album': '专辑', 'artist': '歌手'};

  /// Songs as they are, and all else as tiles.
  Future<Object> _ask(String q, String kind) async {
    if (kind == 'song') return tracksOf(await kernel('search', {'query': q}));
    final got = await kernel('look', {'query': q, 'kind': kind});
    return switch (kind) {
      'playlist' => playlistTiles(playlistsOf(got)),
      'album' => albumTiles(albumsOf(got)),
      _ => artistTiles(artistsOf(got)),
    };
  }

  void _show() {
    final q = _query, kind = _kind;
    setState(() => _found = q.isEmpty ? null : (Loader(() => _ask(q, kind))..load()));
  }

  void _search(String q, {bool now = false}) {
    q = q.trim();
    _wait?.cancel();
    if (q == _query && !now) return;
    if (q.isEmpty) {
      _query = '';
      return _show();
    }
    _wait = Timer(Duration(milliseconds: now ? 0 : 450), () {
      _query = q;
      if (mounted) _show();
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
                placeholder: '歌曲、歌单、专辑、歌手',
                style: TextStyle(color: look.text, fontSize: 17),
                onChanged: _search,
                onSubmitted: (q) => _search(q, now: true),
              ),
            ),
          ),
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 14),
              child: Align(
                alignment: Alignment.centerLeft,
                child: Segments(_kinds, _kind, (k) {
                  _kind = k;
                  _show();
                }),
              ),
            ),
          ),
          if (f == null)
            const SliverToBoxAdapter(child: Message('想听什么，搜搜看'))
          else
            loaded(f, (d) {
              if ((d as List).isEmpty) return const SliverToBoxAdapter(child: Message('什么也没有找到，换个词试试'));
              return d is List<Tile> ? grid(d) : trackList(d as List<Track>);
            }),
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
  bool _saved = false;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([session, lists]),
    builder: (context, _) => Page(
      title: '我的',
      trailing: settingsButton(context),
      onRefresh: session.uid == null ? null : lists.load,
      slivers: [
        if (session.uid == null)
          const SliverToBoxAdapter(
            child: Message('登录后，你的歌单和喜欢的歌都会在这里', action: '扫码登录', onTap: showLogin),
          )
        else ...[
          SliverToBoxAdapter(child: _Shelf(lists.data?.where((p) => p.liked).firstOrNull)),
          loaded(lists, _playlists),
        ],
      ],
    ),
  );

  /// The listener's own playlists or those they saved, never both at once,
  /// under a switch that stays while they pass.
  Widget _playlists(List<Playlist> all) {
    final look = Look.of(context);
    final made = [
          for (final p in all)
            if (!p.saved && !p.liked) p,
        ],
        saved = [
          for (final p in all)
            if (p.saved) p,
        ];
    final shown = _saved ? saved : made;
    return SliverMainAxisGroup(
      slivers: [
        PinnedHeaderSliver(
          child: ColoredBox(
            color: look.bg,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 16, 8, 12),
              child: Row(
                children: [
                  Flexible(child: Segments({false: '我创建的 ${made.length}', true: '我收藏的 ${saved.length}'}, _saved, (v) => setState(() => _saved = v))),
                  const SizedBox(width: 8),
                  IconTap(CupertinoIcons.plus, label: '新建歌单', size: 22, color: look.accent, onTap: newPlaylist),
                ],
              ),
            ),
          ),
        ),
        if (shown.isEmpty) const SliverToBoxAdapter(child: Message('这里还没有歌单')) else grid([for (final p in shown) Tile(p.cover, p.name, _saved ? p.creator : '${p.count} 首', PlaylistPage(p))]),
      ],
    );
  }
}

/// One of a few ways to look at a page.
class Segments<T extends Object> extends StatelessWidget {
  const Segments(this.names, this.now, this.onChanged, {super.key});
  final Map<T, String> names;
  final T now;
  final void Function(T) onChanged;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: const BoxConstraints(maxWidth: 480),
    child: CupertinoSlidingSegmentedControl<T>(
      groupValue: now,
      children: {
        for (final n in names.entries)
          n.key: Container(
            width: double.infinity,
            alignment: Alignment.center,
            constraints: const BoxConstraints(minHeight: 34),
            child: Text(
              n.value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: Look.of(context).text, fontSize: 15, fontWeight: FontWeight.w600),
            ),
          ),
      },
      onValueChanged: (v) => onChanged(v!),
    ),
  );
}

/// The liked songs, and what else is kept.
class _Shelf extends StatelessWidget {
  const _Shelf(this.liked);
  final Playlist? liked;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context), p = liked;
    Widget box(IconData icon, String name, Widget page) => Expanded(
      child: Pressable(
        label: name,
        onTap: () => open(context, page),
        child: Container(
          padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 6),
          decoration: ShapeDecoration(color: look.panel, shape: corners(radiusCover)),
          child: Column(
            children: [
              Icon(icon, size: 22, color: look.accent),
              const SizedBox(height: 7),
              FittedBox(
                fit: BoxFit.scaleDown,
                child: Text(name, style: TextStyle(color: look.text, fontSize: 14)),
              ),
            ],
          ),
        ),
      ),
    );
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 6, 20, 0),
      child: Column(
        children: [
          if (p != null)
            Pressable(
              label: '我喜欢的音乐，${p.count} 首',
              scale: 0.98,
              onTap: () => open(context, PlaylistPage(p)),
              child: Container(
                padding: const EdgeInsets.all(12),
                decoration: ShapeDecoration(color: look.panel, shape: corners(radiusCard)),
                child: Row(
                  children: [
                    Cover(p.cover, size: 64),
                    const SizedBox(width: 16),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            '我喜欢的音乐',
                            style: TextStyle(color: look.text, fontSize: 18, fontWeight: FontWeight.w700),
                          ),
                          const SizedBox(height: 3),
                          Text('${p.count} 首', style: TextStyle(color: look.faint, fontSize: 14)),
                        ],
                      ),
                    ),
                    Icon(CupertinoIcons.heart_fill, size: 24, color: look.accent),
                    const SizedBox(width: 8),
                  ],
                ),
              ),
            ),
          const SizedBox(height: 12),
          Row(
            children: [
              box(CupertinoIcons.clock_fill, '最近播放', const RecentPage()),
              const SizedBox(width: 12),
              box(CupertinoIcons.music_albums_fill, '收藏的专辑', ShelfPage('收藏的专辑', albums, albumTiles)),
              const SizedBox(width: 12),
              box(CupertinoIcons.person_2_fill, '关注的歌手', ShelfPage('关注的歌手', artists, artistTiles)),
            ],
          ),
        ],
      ),
    );
  }
}

void showLogin() => showSheet<void>(root.currentContext!, (_) => const LoginSheet(), width: 460);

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
    final look = Look.of(context), side = math.min(260.0, MediaQuery.sizeOf(context).shortestSide * 0.62);
    return SingleChildScrollView(
      padding: EdgeInsets.only(bottom: 28 + MediaQuery.paddingOf(context).bottom),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const SheetTitle('扫码登录'),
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
