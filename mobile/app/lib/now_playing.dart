import 'dart:async';
import 'dart:math' as math;

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter/scheduler.dart';

import 'api.dart';
import 'cover.dart';
import 'library.dart';
import 'motion.dart';
import 'sheet.dart';

const _white = Color(0xFFFFFFFF), _soft = Color(0xB3FFFFFF), _dim = Color(0x66FFFFFF);

/// The playing page, laid out for its size: the cover beside the lyrics
/// where it is wide, and pages of them a finger slides between where not.
class NowPlaying extends StatefulWidget {
  const NowPlaying({super.key, required this.open, required this.coverKey, required this.onClose, required this.visible});

  /// How far open the page is, 0 to 1. The cover flies in from the bar
  /// until 1, so the page leaves its place empty before.
  final Animation<double> open;
  final GlobalKey coverKey;
  final VoidCallback onClose;
  final bool visible;

  @override
  State<NowPlaying> createState() => _NowPlayingState();
}

class _NowPlayingState extends State<NowPlaying> {
  final _pages = PageController();
  int _page = 0;

  @override
  void dispose() {
    _pages.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([player, session]),
    builder: (context, _) {
      final t = player.track;
      if (t == null) return const SizedBox();
      return LayoutBuilder(
        builder: (context, box) {
          final pad = MediaQuery.paddingOf(context);
          final w = box.maxWidth, h = box.maxHeight - pad.vertical;
          final wide = w > h * 1.05 && w >= 640;
          // Landscape phones are too low for a cover above its controls.
          final low = h < 520;
          final Widget body;
          if (wide) {
            // Room between the cover and the words, so that neither crowds the other.
            final side = math.min(w * 0.36, h - 348).clamp(100.0, 480.0);
            body = Padding(
              padding: EdgeInsets.only(left: w * (low ? 0.05 : 0.08), right: w * 0.05),
              child: Row(
                children: [
                  SizedBox(
                    width: low ? w * 0.42 : math.max(side, 320),
                    child: Center(
                      child: SingleChildScrollView(
                        physics: low ? null : const NeverScrollableScrollPhysics(),
                        // The cover's shadow reaches past its column.
                        clipBehavior: low ? Clip.hardEdge : Clip.none,
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            if (!low) _cover(t, side),
                            SizedBox(height: low ? 8 : 26),
                            Controls(track: t),
                          ],
                        ),
                      ),
                    ),
                  ),
                  SizedBox(width: w * 0.09),
                  Expanded(child: LyricsView(active: widget.visible)),
                ],
              ),
            );
          } else {
            final side = math.min(w - 56, h * 0.46).clamp(120.0, 560.0);
            final inset = math.max(28.0, (w - 560) / 2);
            body = Column(
              children: [
                Expanded(
                  child: PageView(
                    controller: _pages,
                    onPageChanged: (p) => setState(() => _page = p),
                    children: [
                      Center(child: _cover(t, side)),
                      Padding(
                        padding: EdgeInsets.symmetric(horizontal: inset),
                        child: LyricsView(active: widget.visible && _page == 1),
                      ),
                    ],
                  ),
                ),
                Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    for (var i = 0; i < 2; i++)
                      AnimatedContainer(
                        duration: const Duration(milliseconds: 220),
                        curve: Curves.easeOutCubic,
                        margin: const EdgeInsets.all(3),
                        width: i == _page ? 16 : 6,
                        height: 6,
                        decoration: ShapeDecoration(color: i == _page ? _white : _dim, shape: corners(3)),
                      ),
                  ],
                ),
                const SizedBox(height: 14),
                Padding(
                  padding: EdgeInsets.symmetric(horizontal: inset),
                  child: Controls(track: t),
                ),
                const SizedBox(height: 18),
              ],
            );
          }
          return Padding(
            padding: EdgeInsets.fromLTRB(pad.left, pad.top, pad.right, pad.bottom),
            child: Column(
              children: [
                SizedBox(
                  height: 48,
                  child: Stack(
                    alignment: Alignment.center,
                    children: [
                      Container(
                        width: 36,
                        height: 5,
                        decoration: ShapeDecoration(color: _dim, shape: corners(2.5)),
                      ),
                      Row(
                        children: [
                          const SizedBox(width: 12),
                          IconTap(CupertinoIcons.chevron_down, label: '收起', onTap: widget.onClose, color: _white, size: 22),
                          const Spacer(),
                          IconTap(CupertinoIcons.ellipsis, label: '更多', onTap: () => showSong(t, playing: true), color: _white, size: 22),
                          const SizedBox(width: 4),
                          IconTap(CupertinoIcons.list_bullet, label: '待播清单', onTap: () => showQueue(context), color: _white, size: 22),
                          const SizedBox(width: 12),
                        ],
                      ),
                    ],
                  ),
                ),
                Expanded(child: body),
              ],
            ),
          );
        },
      );
    },
  );

  Widget _cover(Track t, double side) => AnimatedBuilder(
    animation: widget.open,
    builder: (_, child) => Opacity(opacity: widget.open.value >= 0.999 ? 1 : 0, child: child),
    child: SizedBox.square(
      key: widget.coverKey,
      dimension: side,
      child: PlayingCover(t.cover, size: side),
    ),
  );
}

/// The cover, a little smaller while paused, as Apple Music has it.
class PlayingCover extends StatelessWidget {
  const PlayingCover(this.url, {super.key, required this.size});
  final String url;
  final double size;

  @override
  Widget build(BuildContext context) => TweenAnimationBuilder<double>(
    tween: Tween(end: player.playing ? 1 : 0.86),
    duration: const Duration(milliseconds: 520),
    curve: Curves.easeOutBack,
    builder: (_, s, child) => Transform.scale(scale: s, child: child),
    child: DecoratedBox(
      decoration: ShapeDecoration(
        shape: corners(radiusCard),
        shadows: const [BoxShadow(color: Color(0x59000000), blurRadius: 40, offset: Offset(0, 18), spreadRadius: -8)],
      ),
      child: Cover(url, size: size, radius: radiusCard),
    ),
  );
}

class Controls extends StatelessWidget {
  const Controls({super.key, required this.track});
  final Track track;

  @override
  Widget build(BuildContext context) {
    final liked = session.liked.contains(track.id);
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    track.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _white, fontSize: 22, fontWeight: FontWeight.w700),
                  ),
                  const SizedBox(height: 3),
                  Text(
                    player.error.isEmpty ? track.artist : player.error,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _soft, fontSize: 16),
                  ),
                ],
              ),
            ),
            if (session.uid != null) ...[
              IconTap(
                liked ? CupertinoIcons.heart_fill : CupertinoIcons.heart,
                label: liked ? '取消喜欢' : '喜欢',
                color: liked ? const Color(0xFFFF5A66) : _white,
                haptic: true,
                onTap: () => like(track, !liked),
              ),
              IconTap(CupertinoIcons.folder_badge_plus, label: '收藏到歌单', color: _white, onTap: () => collect(track)),
            ],
          ],
        ),
        const SizedBox(height: 10),
        Stack(
          alignment: Alignment.bottomCenter,
          children: [
            const Padding(padding: EdgeInsets.only(bottom: 10), child: Scrubber()),
            Pressable(
              label: '音质：${levels[player.level]}',
              onTap: () => showLevels(context),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
                child: DecoratedBox(
                  decoration: ShapeDecoration(color: const Color(0x26FFFFFF), shape: corners(6)),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                    child: Text(
                      levels[player.level] ?? '',
                      style: const TextStyle(color: _soft, fontSize: 11, fontWeight: FontWeight.w600),
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            IconTap(CupertinoIcons.shuffle, label: '随机播放', selected: player.shuffle, size: 20, color: player.shuffle ? _white : _dim, haptic: true, onTap: () => player.setShuffle(!player.shuffle)),
            IconTap(CupertinoIcons.backward_fill, label: '上一首', size: 32, color: _white, haptic: true, onTap: player.previous),
            Pressable(
              label: player.playing ? '暂停' : '播放',
              onTap: player.toggle,
              scale: 0.88,
              haptic: true,
              child: SizedBox.square(
                dimension: 68,
                child: Stack(
                  alignment: Alignment.center,
                  children: [
                    AnimatedSwitcher(
                      duration: const Duration(milliseconds: 160),
                      transitionBuilder: (c, a) => FadeTransition(
                        opacity: a,
                        child: ScaleTransition(scale: Tween(begin: 0.7, end: 1.0).animate(a), child: c),
                      ),
                      child: Icon(player.playing ? CupertinoIcons.pause_fill : CupertinoIcons.play_fill, key: ValueKey(player.playing), size: 46, color: _white),
                    ),
                  ],
                ),
              ),
            ),
            IconTap(CupertinoIcons.forward_fill, label: '下一首', size: 32, color: _white, haptic: true, onTap: player.next),
            IconTap(
              player.repeat == 1 ? CupertinoIcons.repeat_1 : CupertinoIcons.repeat,
              label: const ['顺序播放', '单曲循环', '列表循环'][player.repeat],
              size: 20,
              color: player.repeat == 0 ? _dim : _white,
              haptic: true,
              onTap: player.cycleRepeat,
            ),
          ],
        ),
      ],
    );
  }
}

String clock(int ms) => '${ms ~/ 60000}:${(ms ~/ 1000 % 60).toString().padLeft(2, '0')}';

/// The song's line: it thickens under the finger, and seeks as that lifts.
class Scrubber extends StatefulWidget {
  const Scrubber({super.key});
  @override
  State<Scrubber> createState() => _ScrubberState();
}

class _ScrubberState extends State<Scrubber> with SingleTickerProviderStateMixin {
  late final _grow = AnimationController.unbounded(vsync: this, value: 0);
  Timer? _tick;
  final _at = ValueNotifier(0);
  double? _drag;

  @override
  void initState() {
    super.initState();
    player.addListener(_sync);
    _sync();
  }

  void _sync() {
    _at.value = player.position;
    // The line moves about a pixel in this time: more frames would show
    // nothing new.
    if (player.sounding) {
      _tick ??= Timer.periodic(const Duration(milliseconds: 200), (_) => _at.value = player.position);
    } else {
      _tick?.cancel();
      _tick = null;
    }
  }

  @override
  void dispose() {
    player.removeListener(_sync);
    _tick?.cancel();
    _grow.dispose();
    _at.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) {
      final total = math.max(1, player.duration.inMilliseconds);
      void end() {
        final d = _drag;
        if (d != null) player.seek((d * total).round());
        setState(() => _drag = null);
        _grow.springTo(0, pressSpring);
      }

      return Semantics(
        label: '播放进度',
        slider: true,
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onHorizontalDragStart: (_) {
            setState(() => _drag = player.position / total);
            _grow.springTo(1, pressSpring);
          },
          onHorizontalDragUpdate: (d) => setState(() => _drag = (_drag! + d.delta.dx / box.maxWidth).clamp(0.0, 1.0)),
          onHorizontalDragEnd: (_) => end(),
          onHorizontalDragCancel: () {
            if (_drag != null) end();
          },
          onTapUp: (d) => player.seek((d.localPosition.dx / box.maxWidth * total).round().clamp(0, total)),
          child: RepaintBoundary(
            child: AnimatedBuilder(
              animation: Listenable.merge([_grow, _at]),
              builder: (_, _) {
                final f = _drag ?? (_at.value / total).clamp(0.0, 1.0);
                final thick = 5 + 5 * _grow.value;
                final now = (f * total).round();
                const style = TextStyle(color: _soft, fontSize: 12, fontFeatures: [FontFeature.tabularFigures()]);
                return Column(
                  children: [
                    SizedBox(
                      height: 26,
                      child: Center(
                        child: ClipPath(
                          clipper: ShapeBorderClipper(shape: corners(thick / 2)),
                          child: Container(
                            height: thick,
                            color: const Color(0x40FFFFFF),
                            alignment: Alignment.centerLeft,
                            child: FractionallySizedBox(
                              widthFactor: f,
                              child: const ColoredBox(color: Color(0xE6FFFFFF), child: SizedBox.expand()),
                            ),
                          ),
                        ),
                      ),
                    ),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Text(clock(now), style: style),
                        Text('-${clock(total - now)}', style: style),
                      ],
                    ),
                  ],
                );
              },
            ),
          ),
        ),
      );
    },
  );
}

/// The lyrics, following the song word by word until a finger scrolls them.
class LyricsView extends StatefulWidget {
  const LyricsView({super.key, required this.active});
  final bool active;
  @override
  State<LyricsView> createState() => _LyricsViewState();
}

class _LyricsViewState extends State<LyricsView> with SingleTickerProviderStateMixin {
  final _scroll = ScrollController();
  final _now = ValueNotifier(0);
  late final Ticker _tick = createTicker((_) => _update());
  List<LyricLine>? _lines;
  List<GlobalKey> _keys = [];
  int _line = -1;
  DateTime _handsOff = DateTime(0);

  @override
  void initState() {
    super.initState();
    player.addListener(_sync);
    _sync();
  }

  @override
  void didUpdateWidget(LyricsView old) {
    super.didUpdateWidget(old);
    _sync();
  }

  void _sync() {
    if (!identical(player.lyrics, _lines)) {
      _lines = player.lyrics;
      _keys = [for (final _ in _lines ?? const <LyricLine>[]) GlobalKey()];
      _line = -1;
      if (_scroll.hasClients) _scroll.jumpTo(0);
      if (mounted) setState(() {});
    }
    // Paused or out of sight, no frame is asked for.
    final run = widget.active && player.sounding;
    if (run && !_tick.isActive) _tick.start();
    if (!run && _tick.isActive) _tick.stop();
    _update();
  }

  void _update() {
    final lines = _lines;
    if (lines == null || lines.isEmpty) return;
    _now.value = player.position;
    final i = lineAt(lines, _now.value + 120);
    if (i == _line) return;
    _line = i;
    SchedulerBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      setState(() {});
      _follow();
    });
  }

  void _follow() {
    if (_line < 0 || DateTime.now().isBefore(_handsOff)) return;
    final c = _keys[_line].currentContext;
    if (c == null || !_scroll.hasClients) return;
    final still = MediaQuery.disableAnimationsOf(context);
    Scrollable.ensureVisible(
      c,
      alignment: 0.32,
      duration: Duration(milliseconds: still ? 0 : 560),
      curve: Curves.easeOutQuint,
    );
  }

  @override
  void dispose() {
    player.removeListener(_sync);
    _tick.dispose();
    _scroll.dispose();
    _now.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final lines = _lines;
    if (lines == null) return const Center(child: CupertinoActivityIndicator(color: _soft));
    if (lines.isEmpty) {
      return const Center(
        child: Text('这首歌没有歌词，静静听就好', style: TextStyle(color: _soft, fontSize: 16)),
      );
    }
    return LayoutBuilder(
      builder: (context, box) => ListenableBuilder(
        listenable: settings,
        builder: (context, _) => ShaderMask(
          shaderCallback: (r) =>
              const LinearGradient(begin: Alignment.topCenter, end: Alignment.bottomCenter, colors: [Color(0x00FFFFFF), _white, _white, Color(0x00FFFFFF)], stops: [0, 0.12, 0.8, 1]).createShader(r),
          blendMode: BlendMode.dstIn,
          child: NotificationListener<ScrollStartNotification>(
            onNotification: (n) {
              if (n.dragDetails != null) _handsOff = DateTime.now().add(const Duration(seconds: 4));
              return false;
            },
            child: SingleChildScrollView(
              controller: _scroll,
              padding: EdgeInsets.only(top: box.maxHeight * 0.3, bottom: box.maxHeight * 0.6),
              child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [for (var i = 0; i < lines.length; i++) _row(lines[i], i, box.maxWidth >= 460 && box.maxHeight >= 600)]),
            ),
          ),
        ),
      ),
    );
  }

  Widget _row(LyricLine l, int i, bool large) {
    final on = i == _line;
    final style = TextStyle(color: _white, fontSize: large ? 30 : 25, fontWeight: FontWeight.w700, height: 1.35);
    return Pressable(
      key: _keys[i],
      label: l.text,
      scale: 0.98,
      onTap: () {
        _handsOff = DateTime(0);
        player.seek(l.at);
      },
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: AnimatedScale(
          scale: on ? 1 : 0.94,
          alignment: Alignment.centerLeft,
          duration: const Duration(milliseconds: 420),
          curve: Curves.easeOutCubic,
          child: AnimatedOpacity(
            opacity: on ? 1 : 0.4,
            duration: const Duration(milliseconds: 320),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (on && l.words.isNotEmpty)
                  RepaintBoundary(
                    child: ValueListenableBuilder(
                      valueListenable: _now,
                      builder: (_, now, _) => Text.rich(
                        TextSpan(
                          children: [
                            for (final w in l.words)
                              TextSpan(
                                text: w.text,
                                style: TextStyle(color: _white.withValues(alpha: 0.42 + 0.58 * ((now - w.start) / math.max(1, w.end - w.start)).clamp(0.0, 1.0))),
                              ),
                          ],
                        ),
                        style: style,
                      ),
                    ),
                  )
                else
                  Text(l.text, style: style),
                if (l.trans.isNotEmpty && settings.translation)
                  Padding(
                    padding: const EdgeInsets.only(top: 3),
                    child: Text(
                      l.trans,
                      style: TextStyle(color: _soft, fontSize: large ? 19 : 16, height: 1.35),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

Future<void> showLevels(BuildContext context) async {
  final l = await choose(context, '音质', levels, player.level, note: '无损及以上需要黑胶 VIP，没有时播放所能播放的最高音质；下一首开始生效');
  if (l != null) player.setLevel(l);
}

void showQueue(BuildContext context) {
  final row = ScrollController(initialScrollOffset: math.max(0, player.index - 2) * 58);
  showSheet<void>(context, (context) {
    final look = Look.of(context);
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.62,
      child: ListenableBuilder(
        listenable: player,
        builder: (_, _) => Column(
          children: [
            SheetTitle('待播清单 · ${player.queue.length} 首'),
            Expanded(
              child: ListView.builder(
                controller: row,
                itemExtent: 58,
                padding: EdgeInsets.only(bottom: MediaQuery.paddingOf(context).bottom + 12),
                itemCount: player.queue.length,
                itemBuilder: (_, i) {
                  final t = player.queue[i], on = i == player.index;
                  return Row(
                    children: [
                      Expanded(
                        child: Pressable(
                          label: '${t.name}，${t.artist}',
                          selected: on,
                          scale: 0.98,
                          onTap: () => player.jump(i),
                          child: Padding(
                            padding: const EdgeInsets.only(left: 20),
                            child: Row(
                              children: [
                                Cover(t.cover, size: 42, radius: radiusTile),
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
                                        style: TextStyle(color: on ? look.accent : look.text, fontSize: 15, fontWeight: FontWeight.w600),
                                      ),
                                      Text(
                                        t.artist,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: TextStyle(color: look.faint, fontSize: 13),
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                      if (on)
                        Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 14),
                          child: Icon(CupertinoIcons.speaker_2_fill, size: 16, color: look.accent),
                        )
                      else
                        IconTap(CupertinoIcons.minus_circle, label: '移除${t.name}', size: 19, color: look.faint, onTap: () => player.remove(i)),
                      const SizedBox(width: 8),
                    ],
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }, width: 620).whenComplete(row.dispose);
}

/// The page's ground: the cover far out of focus under its own color.
class PlayingGround extends StatelessWidget {
  const PlayingGround({super.key});

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: player,
    builder: (_, _) {
      final url = player.track?.cover ?? '';
      return FutureBuilder<Color>(
        future: url.isEmpty ? null : tintOf(url),
        initialData: const Color(0xFF3A3A44),
        builder: (_, tint) {
          final c = tint.data!;
          return AnimatedContainer(
            duration: const Duration(milliseconds: 600),
            color: c,
            child: Stack(
              fit: StackFit.expand,
              children: [
                FutureBuilder(
                  future: url.isEmpty ? null : mistOf(url),
                  builder: (_, mist) => AnimatedSwitcher(
                    duration: const Duration(milliseconds: 600),
                    child: mist.data == null
                        ? const SizedBox()
                        : SizedBox.expand(
                            key: ObjectKey(mist.data),
                            child: RawImage(image: mist.data, fit: BoxFit.cover, filterQuality: FilterQuality.medium, opacity: const AlwaysStoppedAnimation(0.5)),
                          ),
                  ),
                ),
                DecoratedBox(
                  decoration: BoxDecoration(
                    gradient: LinearGradient(
                      begin: Alignment.topCenter,
                      end: Alignment.bottomCenter,
                      colors: [c.withValues(alpha: 0.25), Color.lerp(c, const Color(0xFF000000), 0.45)!.withValues(alpha: 0.85)],
                    ),
                  ),
                ),
              ],
            ),
          );
        },
      );
    },
  );
}
