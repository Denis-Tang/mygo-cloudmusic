import 'dart:math' as math;

import 'package:cupertino_ui/cupertino_ui.dart' hide Page;

import 'api.dart';
import 'cover.dart';
import 'motion.dart';
import 'pages.dart';
import 'sheet.dart';

/// What the listener keeps on NetEase, shared by the pages and sheets that
/// show it or add to it.
final lists = Loader(() async => playlistsOf(await kernel('mine', {'id': session.uid})));
final albums = Loader(() async => albumsOf(await kernel('albums')));
final artists = Loader(() async => artistsOf(await kernel('artists')));

int? _account;

/// Another account has others.
void followAccount() {
  if (_account == session.uid) return;
  _account = session.uid;
  for (final l in [lists, albums, artists]) {
    l.clear();
  }
  if (_account != null) lists.load();
}

DateTime _looked = DateTime(0);

@visibleForTesting
void forgetLook() => _looked = DateTime(0);

int _changing = 0;

/// Asks what changed of the listener's playlists on other devices, not more
/// often than every 15 seconds, nor while a change made here is on its way.
///
/// Coming [back] to the screen, it asks for albums and artists as well.
Future<void> sync({bool back = false}) async {
  if (session.uid == null || _changing > 0 || DateTime.now().difference(_looked).inSeconds < 15) return;
  _looked = DateTime.now();
  final heart = _heart();
  if (back && albums.data != null) albums.load();
  if (back && artists.data != null) artists.load();
  await lists.load();
  if (_heart() != heart) await session.refreshLiked();
}

/// How the liked songs stand, as their playlist tells.
(int, int)? _heart() {
  final p = lists.data?.where((p) => p.liked).firstOrNull;
  return p == null ? null : (p.count, p.updated);
}

/// Does what changes something on NetEase, and says how it went.
Future<bool> act(Future<void> Function() change, String done) async {
  _changing++;
  try {
    await change();
    say(done);
    return true;
  } on KernelError catch (e) {
    say(e.message);
    return false;
  } finally {
    _changing--;
    _looked = DateTime.now();
  }
}

void like(Track t, bool on) => session.like(t.id, on).then((_) => lists.load(), onError: (e) => say('$e'));

/// Asks for a name and makes a playlist, with [song] in it if given.
Future<void> newPlaylist([Track? song]) async {
  final name = await askName(root.currentContext!, '新建歌单');
  if (name == null) return;
  await act(() async {
    final Map<String, dynamic> made = await kernel('makePlaylist', {'title': name});
    // NetEase's own list may take seconds to have it.
    void show(Map<String, dynamic> more) {
      final p = Playlist({...made, 'creatorId': session.uid, ...more});
      final all = [...?lists.data?.where((x) => x.id != p.id)];
      if (lists.data != null) lists.put(all..insert(all.indexWhere((x) => x.liked) + 1, p));
    }

    show({});
    if (song == null) return;
    await kernel('addSong', {'id': made['id'], 'song': song.id});
    show({'trackCount': 1, 'cover': song.cover});
  }, song == null ? '歌单「$name」建好了' : '已收藏到「$name」');
  if (lists.data == null) lists.load();
}

/// Which of the listener's playlists to keep [t] in.
void collect(Track t) {
  if (lists.data == null) lists.load();
  showSheet<void>(root.currentContext!, (context) {
    final look = Look.of(context);
    return ListenableBuilder(
      listenable: lists,
      builder: (context, _) => Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const SheetTitle('收藏到歌单'),
          Flexible(
            child: ListView(
              shrinkWrap: true,
              padding: EdgeInsets.only(bottom: MediaQuery.paddingOf(context).bottom + 12),
              children: [
                Line(
                  '新建歌单',
                  leading: Container(
                    width: 46,
                    height: 46,
                    decoration: ShapeDecoration(color: look.press, shape: corners(radiusTile)),
                    child: Icon(CupertinoIcons.plus, size: 20, color: look.accent),
                  ),
                  onTap: () {
                    Navigator.pop(context);
                    newPlaylist(t);
                  },
                ),
                if (lists.data == null)
                  lists.error == null ? const Padding(padding: EdgeInsets.all(24), child: CupertinoActivityIndicator()) : Message(lists.error!, action: '再试一次', onTap: lists.load),
                for (final p in lists.data ?? const <Playlist>[])
                  if (!p.saved)
                    Line(
                      p.liked ? '我喜欢的音乐' : p.name,
                      sub: '${p.count} 首',
                      leading: Cover(p.cover, size: 46, radius: radiusTile),
                      onTap: () {
                        Navigator.pop(context);
                        if (p.liked) return like(t, true);
                        act(() => kernel('addSong', {'id': p.id, 'song': t.id}), '已收藏到「${p.name}」').then((ok) {
                          if (ok) lists.load();
                        });
                      },
                    ),
              ],
            ),
          ),
        ],
      ),
    );
  });
}

/// What can be done with a song.
void showSong(Track t, {Playlist? from, void Function(Track)? onRemoved, bool playing = false}) => showSheet<void>(root.currentContext!, (_) => _SongSheet(t, from, onRemoved, playing));

class _SongSheet extends StatefulWidget {
  const _SongSheet(this.track, this.from, this.onRemoved, this.playing);
  final Track track;
  final Playlist? from;
  final void Function(Track)? onRemoved;

  /// Whether it opened from the playing page, which has more to it.
  final bool playing;

  @override
  State<_SongSheet> createState() => _SongSheetState();
}

class _SongSheetState extends State<_SongSheet> {
  late Track t = widget.track;

  @override
  void initState() {
    super.initState();
    if (t.artists.isEmpty) _more();
  }

  /// A song queued by an older version does not say whose it is by id.
  Future<void> _more() async {
    try {
      final got = tracksOf(await kernel('song', {'id': t.id}));
      if (mounted && got.isNotEmpty) setState(() => t = got.first);
    } on KernelError {
      // The rest of the sheet needs none of it.
    }
  }

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context), liked = session.liked.contains(t.id), from = widget.from;
    Widget line(IconData icon, String text, VoidCallback go, {String? value, bool danger = false}) => Line(
      text,
      icon: icon,
      value: value,
      danger: danger,
      onTap: () {
        Navigator.pop(context);
        go();
      },
    );
    return SingleChildScrollView(
      padding: EdgeInsets.only(bottom: MediaQuery.paddingOf(context).bottom + 12),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 8, 20, 12),
            child: Row(
              children: [
                Cover(t.cover, size: 54, radius: radiusTile),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        t.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: look.text, fontSize: 17, fontWeight: FontWeight.w700),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        t.artist,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: look.faint, fontSize: 14),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
          if (session.uid != null) ...[
            line(liked ? CupertinoIcons.heart_fill : CupertinoIcons.heart, liked ? '取消喜欢' : '喜欢', () => like(t, !liked)),
            line(CupertinoIcons.folder_badge_plus, '收藏到歌单', () => collect(t)),
          ],
          if (!widget.playing) ...[
            line(CupertinoIcons.text_insert, '下一首播放', () {
              player.add([t], next: true);
              say('下一首就放「${t.name}」');
            }),
            line(CupertinoIcons.text_append, '加到待播清单末尾', () {
              player.add([t], next: false);
              say('已加到待播清单');
            }),
          ],
          for (final a in t.artists)
            if (a.id != 0) line(CupertinoIcons.person, '歌手：${a.name}', () => goTo(ArtistPage(a))),
          if (t.albumId != 0) line(CupertinoIcons.music_albums, '专辑：${t.album}', () => goTo(AlbumPage(Album.named(t.albumId, t.album, t.artist, t.cover)))),
          line(CupertinoIcons.chat_bubble, '评论', () => goTo(CommentsPage(t))),
          if (widget.playing) line(CupertinoIcons.moon, '定时关闭', chooseSleep, value: sleepLeft()),
          if (from != null && from.mine && !from.liked)
            line(CupertinoIcons.minus_circle, '从歌单中移除', danger: true, () async {
              if (await act(() => kernel('takeSongAway', {'id': from.id, 'song': t.id}), '已从「${from.name}」移除')) {
                widget.onRemoved?.call(t);
                lists.load();
              }
            }),
        ],
      ),
    );
  }
}

String sleepLeft() {
  final at = player.sleepsAt;
  if (at == null) return '关';
  return '还剩 ${math.max(1, (at.difference(DateTime.now()).inSeconds / 60).ceil())} 分钟';
}

Future<void> chooseSleep() async {
  final n = await choose(root.currentContext!, '定时关闭', const {0: '关', 15: '15 分钟后', 30: '30 分钟后', 45: '45 分钟后', 60: '1 小时后', 90: '1 个半小时后'}, player.sleepsAt == null ? 0 : null);
  if (n == null) return;
  player.sleep(n);
  if (n > 0) say('$n 分钟后暂停播放');
}

/// The top of a playlist's, album's or artist's page.
class _Head extends StatelessWidget {
  const _Head({required this.cover, required this.lines, this.button, this.round = false});
  final String cover;
  final List<Widget> lines;
  final Widget? button;
  final bool round;

  @override
  Widget build(BuildContext context) {
    final side = math.min(220.0, MediaQuery.sizeOf(context).width * 0.5);
    return SliverToBoxAdapter(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 16),
        child: Column(
          children: [
            round ? ClipOval(child: Cover(cover, size: side, radius: 0)) : Cover(cover, size: side, radius: radiusCard),
            const SizedBox(height: 12),
            ...lines,
            if (button != null) ...[const SizedBox(height: 12), button!],
          ],
        ),
      ),
    );
  }
}

/// Keeps or lets go, as it says.
class KeepButton extends StatelessWidget {
  const KeepButton({super.key, required this.on, required this.onTap, this.name = '收藏'});
  final bool on;
  final String name;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => PillButton(on ? '已$name' : name, small: true, quiet: true, icon: on ? CupertinoIcons.checkmark : CupertinoIcons.plus, onTap: onTap);
}

class PlaylistPage extends StatefulWidget {
  const PlaylistPage(this.playlist, {super.key});
  final Playlist playlist;
  @override
  State<PlaylistPage> createState() => _PlaylistPageState();
}

class _PlaylistPageState extends State<PlaylistPage> {
  late Playlist p = widget.playlist;
  bool? _saved;
  late final songs = Loader(() async {
    final got = await kernel('playlist', {'id': p.id});
    p = Playlist(got['playlist']);
    _saved ??= p.saved;
    return tracksOf(got['tracks']);
  })..load();

  /// How the listener's lists have it, once they do.
  Playlist? _listed;

  @override
  void initState() {
    super.initState();
    lists.addListener(_follow);
    _follow();
  }

  @override
  void dispose() {
    lists.removeListener(_follow);
    super.dispose();
  }

  /// Follows what other devices do to it: new songs show, and a playlist
  /// deleted is left.
  void _follow() {
    final all = lists.data, was = _listed;
    if (all == null) return;
    final now = all.where((x) => x.id == p.id).firstOrNull;
    _listed = now;
    if (was == null) {
      if (now != null && !p.mine && _saved == false) setState(() => _saved = true);
      return;
    }
    if (now == null) {
      if (!p.mine) setState(() => _saved = false);
      if (p.mine && !_deleting) {
        final here = ModalRoute.of(context);
        if (here != null && here.isActive) Navigator.of(context).removeRoute(here);
        say('这个歌单已在其他设备上删除');
      }
      return;
    }
    if (now.count != was.count || now.updated != was.updated || now.name != was.name) songs.load();
  }

  bool _deleting = false;

  Future<void> _save(bool on) async {
    if (await act(() => kernel('savePlaylist', {'id': p.id, 'on': on}), on ? '已收藏歌单' : '已取消收藏')) {
      if (mounted) setState(() => _saved = on);
      lists.load();
    }
  }

  void _edit() => showSheet<void>(
    context,
    (context) => Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        SheetTitle(p.name),
        Line(
          '重命名',
          icon: CupertinoIcons.pencil,
          onTap: () {
            Navigator.pop(context);
            _rename();
          },
        ),
        Line(
          '删除歌单',
          icon: CupertinoIcons.trash,
          danger: true,
          onTap: () {
            Navigator.pop(context);
            _delete();
          },
        ),
        SizedBox(height: MediaQuery.paddingOf(context).bottom + 12),
      ],
    ),
  );

  Future<void> _rename() async {
    final name = await askName(root.currentContext!, '重命名', was: p.name);
    if (name == null) return;
    if (await act(() => kernel('namePlaylist', {'id': p.id, 'title': name}), '已改名为「$name」')) {
      lists.load();
      songs.load();
    }
  }

  Future<void> _delete() async {
    if (!await sure(root.currentContext!, '删除「${p.name}」？', '歌单会从你的网易云账号里删掉，不能恢复；里面的歌不受影响。', '删除歌单')) return;
    _deleting = true;
    if (await act(() => kernel('dropPlaylist', {'id': p.id}), '歌单已删除')) {
      final all = lists.data;
      if (all != null) lists.put([...all.where((x) => x.id != p.id)]);
      if (mounted) Navigator.pop(context);
    } else {
      _deleting = false;
    }
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([songs, session]),
    builder: (context, _) {
      final look = Look.of(context);
      return Page(
        title: p.liked && p.mine ? '我喜欢的音乐' : p.name,
        trailing: p.mine && !p.liked && songs.data != null ? IconTap(CupertinoIcons.ellipsis_circle, label: '编辑歌单', color: look.accent, onTap: _edit) : null,
        slivers: [
          _Head(
            cover: p.cover,
            lines: [
              Text([if (p.creator.isNotEmpty) p.creator, '${p.count} 首'].join(' · '), style: TextStyle(color: look.faint, fontSize: 14)),
            ],
            button: session.uid != null && songs.data != null && !p.mine ? KeepButton(on: _saved!, onTap: () => _save(!_saved!)) : null,
          ),
          if (songs.data != null) playButtons(songs.data!),
          loaded(
            songs,
            (d) => trackList(
              d,
              numbered: true,
              from: p,
              onRemoved: (t) {
                songs.data!.removeWhere((x) => x.id == t.id);
                songs.changed();
              },
            ),
          ),
        ],
      );
    },
  );
}

class AlbumPage extends StatefulWidget {
  const AlbumPage(this.album, {super.key});
  final Album album;
  @override
  State<AlbumPage> createState() => _AlbumPageState();
}

class _AlbumPageState extends State<AlbumPage> {
  late Album a = widget.album;
  late final songs = Loader(() async {
    final got = await kernel('album', {'id': a.id});
    a = Album(got['album']);
    return tracksOf(got['tracks']);
  })..load();

  @override
  void initState() {
    super.initState();
    if (session.uid != null && albums.data == null) albums.load();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([songs, albums]),
    builder: (context, _) {
      final look = Look.of(context), kept = albums.data?.any((x) => x.id == a.id);
      final day = '${a.at.year}年${a.at.month}月${a.at.day}日';
      return Page(
        title: a.name,
        slivers: [
          _Head(
            cover: a.cover,
            lines: [
              Text(
                a.artist,
                textAlign: TextAlign.center,
                style: TextStyle(color: look.text, fontSize: 16, fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 3),
              Text([if (a.at.year > 1970) day, if (songs.data != null) '${songs.data!.length} 首'].join(' · '), style: TextStyle(color: look.faint, fontSize: 14)),
            ],
            button: kept == null
                ? null
                : KeepButton(
                    on: kept,
                    onTap: () async {
                      if (await act(() => kernel('collectAlbum', {'id': a.id, 'on': !kept}), kept ? '已取消收藏' : '已收藏专辑')) albums.load();
                    },
                  ),
          ),
          if (songs.data != null) playButtons(songs.data!),
          loaded(songs, (d) => trackList(d, numbered: true)),
        ],
      );
    },
  );
}

class ArtistPage extends StatefulWidget {
  const ArtistPage(this.artist, {super.key});
  final Artist artist;
  @override
  State<ArtistPage> createState() => _ArtistPageState();
}

class _ArtistPageState extends State<ArtistPage> {
  late Artist a = widget.artist;
  bool _followed = false, _all = false;
  late final page = Loader(() async {
    final got = await kernel('artist', {'id': a.id});
    a = Artist(got['artist']);
    _followed = got['followed'] ?? false;
    return (tracksOf(got['tracks']), albumsOf(got['albums']));
  })..load();

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: page,
    builder: (context, _) {
      final look = Look.of(context), got = page.data;
      return Page(
        title: a.name,
        slivers: [
          _Head(
            cover: a.cover,
            round: true,
            lines: const [],
            button: got == null || session.uid == null
                ? null
                : KeepButton(
                    name: '关注',
                    on: _followed,
                    onTap: () async {
                      final on = !_followed;
                      if (!await act(() => kernel('followArtist', {'id': a.id, 'on': on}), on ? '已关注' : '已取消关注')) return;
                      if (mounted) setState(() => _followed = on);
                      artists.load();
                    },
                  ),
          ),
          if (got == null)
            loaded(page, (_) => loading())
          else ...[
            if (got.$1.isNotEmpty) ...[
              playButtons(got.$1),
              heading(context, '热门歌曲'),
              SliverFixedExtentList.builder(itemExtent: 64, itemCount: _all ? got.$1.length : math.min(8, got.$1.length), itemBuilder: (_, i) => TrackRow(got.$1, i, numbered: true)),
              if (!_all && got.$1.length > 8)
                SliverToBoxAdapter(
                  child: Pressable(
                    label: '全部 ${got.$1.length} 首',
                    onTap: () => setState(() => _all = true),
                    child: Padding(
                      padding: const EdgeInsets.all(14),
                      child: Text(
                        '全部 ${got.$1.length} 首',
                        textAlign: TextAlign.center,
                        style: TextStyle(color: look.accent, fontSize: 15, fontWeight: FontWeight.w600),
                      ),
                    ),
                  ),
                ),
            ],
            if (got.$2.isNotEmpty) ...[heading(context, '专辑'), grid(albumTiles(got.$2, dated: true))],
          ],
        ],
      );
    },
  );
}

/// The albums or artists the listener keeps.
class ShelfPage<T> extends StatefulWidget {
  const ShelfPage(this.title, this.from, this.tiles, {super.key});
  final String title;
  final Loader<List<T>> from;
  final List<Tile> Function(List<T>) tiles;
  @override
  State<ShelfPage<T>> createState() => _ShelfPageState<T>();
}

class _ShelfPageState<T> extends State<ShelfPage<T>> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => widget.from.load());
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: widget.from,
    builder: (_, _) => Page(
      title: widget.title,
      onRefresh: widget.from.load,
      slivers: [loaded(widget.from, (d) => d.isEmpty ? const SliverToBoxAdapter(child: Message('这里还是空的')) : grid(widget.tiles(d)))],
    ),
  );
}

class RecentPage extends StatefulWidget {
  const RecentPage({super.key});
  @override
  State<RecentPage> createState() => _RecentPageState();
}

class _RecentPageState extends State<RecentPage> {
  final songs = Loader(() async => tracksOf(await kernel('recent')))..load();

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: songs,
    builder: (_, _) => Page(
      title: '最近播放',
      onRefresh: songs.load,
      slivers: [
        if (songs.data?.isNotEmpty ?? false) playButtons(songs.data!),
        loaded(songs, (d) => d.isEmpty ? const SliverToBoxAdapter(child: Message('还没有播放记录')) : trackList(d)),
      ],
    ),
  );
}

class CommentsPage extends StatefulWidget {
  const CommentsPage(this.track, {super.key});
  final Track track;
  @override
  State<CommentsPage> createState() => _CommentsPageState();
}

class _CommentsPageState extends State<CommentsPage> {
  final _latest = <dynamic>[];
  bool _more = false, _asking = false;
  late final first = Loader(() async {
    final got = await kernel('comments', {'id': widget.track.id});
    _latest
      ..clear()
      ..addAll(got['latest']);
    _more = got['more'];
    return got;
  })..load();

  Future<void> _next() async {
    if (!_more || _asking) return;
    _asking = true;
    try {
      final got = await kernel('comments', {'id': widget.track.id, 'offset': _latest.length});
      _latest.addAll(got['latest']);
      _more = got['more'] && (got['latest'] as List).isNotEmpty;
    } on KernelError {
      _more = false;
    }
    _asking = false;
    if (mounted) setState(() {});
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: first,
    builder: (context, _) {
      final hot = first.data?['hot'] as List? ?? const [];
      return Page(
        title: '评论',
        slivers: [
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 4),
              child: Text('${widget.track.name} · ${widget.track.artist}', style: TextStyle(color: Look.of(context).faint, fontSize: 15)),
            ),
          ),
          if (first.data == null)
            loaded(first, (_) => loading())
          else ...[
            if (hot.isNotEmpty) ...[heading(context, '热门'), SliverList.builder(itemCount: hot.length, itemBuilder: (_, i) => _Comment(hot[i]))],
            heading(context, '最新', count: first.data['total']),
            SliverList.builder(
              itemCount: _latest.length + (_more ? 1 : 0),
              itemBuilder: (_, i) {
                if (i < _latest.length) return _Comment(_latest[i]);
                WidgetsBinding.instance.addPostFrameCallback((_) => _next());
                return const Padding(padding: EdgeInsets.all(24), child: CupertinoActivityIndicator());
              },
            ),
          ],
        ],
      );
    },
  );
}

class _Comment extends StatelessWidget {
  const _Comment(this.c);
  final dynamic c;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context), at = DateTime.fromMillisecondsSinceEpoch(c['at']);
    final faint = TextStyle(color: look.faint, fontSize: 13);
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 10, 20, 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ClipOval(child: Cover(c['avatar'], size: 38, radius: 0)),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(c['name'], maxLines: 1, overflow: TextOverflow.ellipsis, style: faint),
                    ),
                    if (c['likes'] > 0) ...[Text('${c['likes']}', style: faint), const SizedBox(width: 4), Icon(CupertinoIcons.hand_thumbsup, size: 13, color: look.faint)],
                  ],
                ),
                const SizedBox(height: 4),
                Text(c['text'], style: TextStyle(color: look.text, fontSize: 15.5, height: 1.5)),
                if (c['to'] != null)
                  Container(
                    margin: const EdgeInsets.only(top: 6),
                    padding: const EdgeInsets.all(10),
                    decoration: ShapeDecoration(color: look.panel, shape: corners(radiusTile)),
                    child: Text(c['to'], maxLines: 4, overflow: TextOverflow.ellipsis, style: faint.copyWith(height: 1.5)),
                  ),
                const SizedBox(height: 4),
                Text('${at.year}年${at.month}月${at.day}日', style: faint.copyWith(fontSize: 12)),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
