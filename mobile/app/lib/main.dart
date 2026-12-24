import 'dart:async';
import 'dart:io';
import 'dart:math' as math;
import 'dart:ui';

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter/services.dart';

import 'api.dart';
import 'cover.dart';
import 'motion.dart';
import 'now_playing.dart';
import 'library.dart';
import 'pages.dart';
import 'settings_page.dart';
import 'sheet.dart';

/// Pictures are asked for as the desktop asks (internal/netease).
class _Browser extends HttpOverrides {
  @override
  HttpClient createHttpClient(SecurityContext? context) => super.createHttpClient(context)
    ..userAgent = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15'
    ..connectionTimeout = const Duration(seconds: 8);
}

void main() {
  HttpOverrides.global = _Browser();
  WidgetsFlutterBinding.ensureInitialized();
  SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  // Some 120 covers of a grid stay ready; the rest are read from the device.
  PaintingBinding.instance.imageCache.maximumSizeBytes = 110 << 20;
  Timer(const Duration(seconds: 20), () => trimCovers().ignore());
  settings.load();
  session.load();
  runApp(const MusicApp());
}

class MusicApp extends StatelessWidget {
  const MusicApp({super.key});

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: settings,
    builder: (context, _) => MediaQuery(
      data: MediaQuery.of(context).copyWith(
        platformBrightness: switch (settings.theme) {
          'light' => Brightness.light,
          'dark' => Brightness.dark,
          _ => null,
        },
      ),
      child: _app(context),
    ),
  );

  Widget _app(BuildContext context) => CupertinoApp(
    navigatorKey: root,
    title: 'MyGo 云音乐',
    debugShowCheckedModeBanner: false,
    locale: const Locale('zh', 'CN'),
    supportedLocales: const [Locale('zh', 'CN'), Locale('en')],
    localizationsDelegates: GlobalCupertinoLocalizations.delegates,
    builder: (context, child) {
      final look = Look.of(context);
      return CupertinoTheme(
        data: CupertinoThemeData(
          brightness: look.dark ? Brightness.dark : Brightness.light,
          primaryColor: look.accent,
          scaffoldBackgroundColor: look.bg,
          textTheme: CupertinoTextThemeData(
            primaryColor: look.accent,
            textStyle: TextStyle(color: look.text, fontSize: 16),
            navLargeTitleTextStyle: TextStyle(color: look.text, fontSize: 32, fontWeight: FontWeight.w700),
            navTitleTextStyle: TextStyle(color: look.text, fontSize: 17, fontWeight: FontWeight.w600),
          ),
        ),
        child: DefaultTextStyle(
          style: TextStyle(color: look.text, fontSize: 16),
          child: child!,
        ),
      );
    },
    home: const Shell(),
  );
}

const _tabs = [(CupertinoIcons.house_fill, '首页'), (CupertinoIcons.music_albums_fill, '我的'), (CupertinoIcons.search, '搜索')];

const _tabBar = 60.0, _mini = 56.0, _small = 52.0, _edge = 14.0, _side = 220.0;

/// The tabs, the bar of what plays, and the playing page that opens from it.
class Shell extends StatefulWidget {
  const Shell({super.key});
  @override
  State<Shell> createState() => _ShellState();
}

class _ShellState extends State<Shell> with TickerProviderStateMixin, WidgetsBindingObserver {
  final _nav = [for (final _ in _tabs) GlobalKey<NavigatorState>()];
  final _coverKey = GlobalKey(), _stage = GlobalKey();
  late final _open = AnimationController.unbounded(vsync: this, value: 0);
  late final _fold = AnimationController.unbounded(vsync: this, value: 0);
  int _tab = 0;
  final _built = {0};
  bool _wantOpen = false, _wantFold = false, _sidebar = true;

  /// Set while a finger lifts the bar into the page: the bar stays below, as
  /// the drag is its own.
  bool _lifting = false;

  /// A phone on its side has no height to spare: its tabs rest folded.
  bool _low = false;
  Rect? _coverTo;

  @override
  void initState() {
    super.initState();
    session.addListener(followAccount);
    WidgetsBinding.instance.addObserver(this);
    _watch();
    goTo = (page) {
      if (_wantOpen) _setOpen(false);
      _nav[_tab].currentState?.push(CupertinoPageRoute(builder: (_) => page));
    };
  }

  @override
  void dispose() {
    session.removeListener(followAccount);
    WidgetsBinding.instance.removeObserver(this);
    _again?.cancel();
    _open.dispose();
    _fold.dispose();
    super.dispose();
  }

  Timer? _again;

  /// On screen, looks now and then for what other devices changed.
  void _watch() {
    _again?.cancel();
    _again = Timer.periodic(const Duration(minutes: 2), (_) => sync());
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      sync(back: true);
      _watch();
    } else if (state == AppLifecycleState.paused) {
      _again?.cancel();
    }
  }

  void _setOpen(bool on, [double velocity = 0]) {
    if (on) FocusManager.instance.primaryFocus?.unfocus();
    if (_wantOpen != on) setState(() => _wantOpen = on);
    final s = MediaQuery.disableAnimationsOf(context) ? spring(200, 0) : playingSpring;
    _open.springTo(on ? 1 : 0, s, velocity: velocity == 0 ? null : velocity);
  }

  void _drop(double v) {
    if (!_lifting) return;
    setState(() => _lifting = false);
    _setOpen(v.abs() > 0.7 ? v > 0 : _open.value > 0.28, v);
  }

  void _setFold(bool on) {
    if (_wantFold == on) return;
    _wantFold = on;
    _fold.springTo(on ? 1 : 0, barSpring);
  }

  double _went = 0;

  /// Folds the tabs once a finger has gone down the page a little way, and
  /// unfolds them once it comes back, or at the top. What springs back past
  /// the page's ends says nothing.
  bool _scrolled(ScrollUpdateNotification n) {
    final m = n.metrics, d = n.scrollDelta ?? 0;
    if (m.axis != Axis.vertical || m.maxScrollExtent < 200) return false;
    if (m.pixels <= 0) {
      _went = 0;
      _setFold(_low);
      return false;
    }
    if (m.pixels >= m.maxScrollExtent) return false;
    _went = d.sign == _went.sign ? _went + d : d;
    if (_went > 24) _setFold(true);
    if (_went < -24) _setFold(false);
    return false;
  }

  void _select(int i) {
    _setFold(_low);
    if (i == 1) sync();
    if (i == _tab) return _nav[i].currentState?.popUntil((r) => r.isFirst);
    setState(() {
      _tab = i;
      _built.add(i);
    });
  }

  void _back() {
    if (_wantOpen) return _setOpen(false);
    final nav = _nav[_tab].currentState;
    if (nav != null && nav.canPop()) return nav.pop();
    if (_tab != 0) return _select(0);
    // Home: leave, and the music plays on.
    SystemNavigator.pop();
  }

  /// Where the playing page has its cover, for the bar's to fly to.
  void _measure() => WidgetsBinding.instance.addPostFrameCallback((_) {
    final box = _coverKey.currentContext?.findRenderObject() as RenderBox?;
    final stage = _stage.currentContext?.findRenderObject() as RenderBox?;
    if (box == null || stage == null || !box.attached || !box.hasSize) return;
    final to = box.localToGlobal(Offset.zero, ancestor: stage) & box.size;
    if (to != _coverTo && mounted) setState(() => _coverTo = to);
  });

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: false,
    onPopInvokedWithResult: (did, _) {
      if (!did) _back();
    },
    child: AnnotatedRegion(
      value: (_wantOpen || Look.of(context).dark ? SystemUiOverlayStyle.light : SystemUiOverlayStyle.dark).copyWith(
        statusBarColor: const Color(0x00000000),
        systemNavigationBarColor: const Color(0x00000000),
        systemNavigationBarContrastEnforced: false,
      ),
      child: LayoutBuilder(
        builder: (context, box) {
          final pad = MediaQuery.paddingOf(context);
          final wide = box.maxWidth >= 840 && box.maxHeight >= 500;
          if (_low != box.maxHeight < 500) {
            _low = !_low;
            WidgetsBinding.instance.addPostFrameCallback((_) {
              if (mounted) _setFold(_low);
            });
          }
          final look = Look.of(context);
          return ListenableBuilder(
            listenable: player,
            builder: (context, _) {
              final has = player.track != null;
              final room =
                  pad.bottom +
                  (wide
                      ? (has ? _mini + 20 : 0)
                      : _low
                      ? _small + _edge
                      : _tabBar + _edge + (has ? _mini + 8 : 0));
              // Pages keep clear of a camera at the side; their ground runs under it.
              final left = pad.left + (wide && _sidebar ? _side : 0.0);
              // Wholly covered by the playing page, what is below is not drawn.
              Widget below(Widget child) => AnimatedBuilder(
                animation: _open,
                builder: (_, child) => Offstage(offstage: has && _wantOpen && _open.value >= 1, child: child),
                child: child,
              );
              return ColoredBox(
                color: look.bg,
                child: Stack(
                  children: [
                    AnimatedPositioned(
                      duration: const Duration(milliseconds: 360),
                      curve: Curves.easeOutCubic,
                      left: left,
                      top: 0,
                      bottom: 0,
                      width: box.maxWidth - left - pad.right,
                      child: below(
                        BarRoom(
                          bottom: room,
                          sidebar: wide && _sidebar,
                          unfold: wide && !_sidebar ? () => setState(() => _sidebar = true) : null,
                          child: NotificationListener<ScrollUpdateNotification>(
                            onNotification: wide ? null : _scrolled,
                            child: ClipRect(
                              clipBehavior: pad.horizontal > 0 ? Clip.hardEdge : Clip.none,
                              child: MediaQuery.removePadding(
                                context: context,
                                removeLeft: true,
                                removeRight: true,
                                child: Stack(
                                  children: [
                                    for (var i = 0; i < _tabs.length; i++)
                                      if (_built.contains(i))
                                        Offstage(
                                          offstage: i != _tab,
                                          child: TickerMode(
                                            enabled: i == _tab,
                                            child: Navigator(
                                              key: _nav[i],
                                              onGenerateRoute: (_) => CupertinoPageRoute(builder: (_) => const [HomePage(), MinePage(), SearchPage()][i]),
                                            ),
                                          ),
                                        ),
                                  ],
                                ),
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                    if (wide) _sidebarPanel(look, pad),
                    Positioned.fill(
                      child: AnimatedBuilder(animation: Listenable.merge([_open, _fold]), builder: (context, _) => _bars(context, box.biggest, pad, wide, left, look, has)),
                    ),
                  ],
                ),
              );
            },
          );
        },
      ),
    ),
  );

  Widget _sidebarPanel(Look look, EdgeInsets pad) => AnimatedPositioned(
    duration: const Duration(milliseconds: 360),
    curve: Curves.easeOutCubic,
    left: _sidebar ? 0 : -_side - pad.left,
    top: 0,
    bottom: 0,
    width: _side + pad.left,
    child: ExcludeSemantics(
      excluding: !_sidebar,
      child: Container(
        color: look.panel,
        padding: EdgeInsets.fromLTRB(12 + pad.left, pad.top + 16, 12, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.only(left: 12, bottom: 14),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      '云音乐',
                      style: TextStyle(color: look.text, fontSize: 24, fontWeight: FontWeight.w700),
                    ),
                  ),
                  IconTap(CupertinoIcons.sidebar_left, label: '收起侧栏', size: 21, color: look.muted, onTap: () => setState(() => _sidebar = false)),
                ],
              ),
            ),
            for (var i = 0; i < _tabs.length; i++)
              Pressable(
                label: _tabs[i].$2,
                selected: i == _tab,
                onTap: () => _select(i),
                child: AnimatedContainer(
                  duration: const Duration(milliseconds: 200),
                  height: 46,
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  decoration: ShapeDecoration(color: i == _tab ? look.press : look.press.withValues(alpha: 0), shape: corners(radiusCover)),
                  child: Row(
                    children: [
                      Icon(_tabs[i].$1, size: 20, color: i == _tab ? look.accent : look.muted),
                      const SizedBox(width: 12),
                      Text(
                        _tabs[i].$2,
                        style: TextStyle(color: look.text, fontSize: 16, fontWeight: i == _tab ? FontWeight.w600 : FontWeight.w400),
                      ),
                    ],
                  ),
                ),
              ),
            const Spacer(),
            Pressable(
              label: '设置',
              onTap: showSettings,
              child: SizedBox(
                height: 46,
                child: Row(
                  children: [
                    const SizedBox(width: 12),
                    Icon(CupertinoIcons.gear, size: 20, color: look.muted),
                    const SizedBox(width: 12),
                    Text('设置', style: TextStyle(color: look.text, fontSize: 16)),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    ),
  );

  Widget _glass(Look look, double radius, Widget child) => DecoratedBox(
    decoration: ShapeDecoration(
      shape: corners(radius),
      shadows: [BoxShadow(color: Color(look.dark ? 0x73000000 : 0x29000000), blurRadius: 24, offset: const Offset(0, 8), spreadRadius: -6)],
    ),
    child: ClipPath(
      clipper: ShapeBorderClipper(shape: corners(radius)),
      child: BackdropFilter(
        filter: ImageFilter.blur(sigmaX: 24, sigmaY: 24),
        child: DecoratedBox(
          decoration: ShapeDecoration(
            color: look.panel.withValues(alpha: 0.78),
            shape: corners(radius, BorderSide(color: look.hairline)),
          ),
          child: child,
        ),
      ),
    ),
  );

  Widget _bars(BuildContext context, Size size, EdgeInsets pad, bool wide, double left, Look look, bool has) {
    final o = _open.value, open = o.clamp(0.0, 1.0);
    final f = wide ? 0.0 : _fold.value;
    final bottom = size.height - math.max(pad.bottom, 10);
    // Folded, the tabs are one round button and what plays sits beside it.
    final span = math.min(size.width - 2 * (_edge + math.max(pad.left, pad.right)), 560.0), x0 = (size.width - span) / 2;
    final tabs = Rect.lerp(Rect.fromLTWH(x0, bottom - _tabBar, span, _tabBar), Rect.fromLTWH(x0, bottom - _small, _small, _small), f)!;
    final Rect mini;
    if (wide) {
      final w = math.min(size.width - left - 48, 680.0);
      mini = Rect.fromLTWH(left + (size.width - left - w) / 2, bottom - _mini - 6, w, _mini);
    } else {
      mini = Rect.lerp(Rect.fromLTWH(x0, bottom - _tabBar - 8 - _mini, span, _mini), Rect.fromLTWH(x0 + _small + 8, bottom - _small, span - _small - 8, _small), f)!;
    }
    final full = Offset.zero & size;
    final sheet = Rect.lerp(mini, full, o)!;
    final radius = lerpDouble(mini.height / 2.6, _wantOpen && o >= 1 ? 0 : 30, open)!;
    final showing = has && o > 0.001;
    if (showing) _measure();
    final from = Rect.fromLTWH(mini.left + 7, mini.top + 7, mini.height - 14, mini.height - 14);
    // Paused, the page shows the cover smaller: it lands at that size.
    final at = _coverTo?.shift(sheet.topLeft);
    final to = at == null || player.playing ? at : Rect.fromCenter(center: at.center, width: at.width * 0.86, height: at.height * 0.86);
    return Stack(
      children: [
        if (!wide && open < 1) Positioned.fromRect(rect: tabs.shift(Offset(0, open * 140)), child: _glass(look, tabs.height / 2.3, _tabRow(look, f, tabs.width))),
        if (has && (!showing || _lifting)) Positioned.fromRect(key: const ValueKey('bar'), rect: mini, child: _glass(look, mini.height / 2.6, _miniRow(look, true))),
        if (showing) ...[
          Positioned.fill(
            child: IgnorePointer(child: ColoredBox(color: Color.fromRGBO(0, 0, 0, 0.35 * open))),
          ),
          Positioned.fromRect(
            rect: sheet,
            child: GestureDetector(
              onVerticalDragUpdate: (d) => _open.value = (_open.value - d.delta.dy / size.height).clamp(0.0, 1.0),
              onVerticalDragEnd: (d) {
                final v = -(d.primaryVelocity ?? 0) / size.height;
                _setOpen(v.abs() > 0.7 ? v > 0 : _open.value > 0.72, v);
              },
              child: ClipPath(
                clipBehavior: radius > 0 ? Clip.antiAlias : Clip.none,
                clipper: ShapeBorderClipper(shape: corners(radius)),
                child: Stack(
                  children: [
                    Positioned.fill(child: ColoredBox(color: look.panel)),
                    Positioned.fill(
                      child: Opacity(opacity: (open * 2.5).clamp(0.0, 1.0), child: const PlayingGround()),
                    ),
                    Positioned(
                      left: 0,
                      right: 0,
                      top: 0,
                      height: mini.height,
                      child: Opacity(
                        opacity: (1 - open * 5).clamp(0.0, 1.0),
                        child: IgnorePointer(child: _miniRow(look, false)),
                      ),
                    ),
                    Positioned(
                      left: 0,
                      top: 0,
                      width: size.width,
                      height: size.height,
                      child: Opacity(
                        opacity: ((open - 0.35) / 0.5).clamp(0.0, 1.0),
                        child: KeyedSubtree(
                          key: _stage,
                          child: NowPlaying(open: _open, coverKey: _coverKey, onClose: () => _setOpen(false), visible: _wantOpen),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          if (o < 0.999 && to != null && to.width > 0)
            Positioned.fromRect(
              rect: Rect.lerp(from, to, o)!,
              child: IgnorePointer(
                child: LayoutBuilder(
                  builder: (_, b) => FittedBox(child: Cover(player.track!.cover, size: 300, radius: lerpDouble(radiusTile, radiusCard, open)! * 300 / math.max(1, b.maxWidth))),
                ),
              ),
            ),
        ],
      ],
    );
  }

  Widget _miniRow(Look look, bool live) {
    final t = player.track!;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onVerticalDragUpdate: !live ? null : (d) => _open.value = (_open.value - d.delta.dy / MediaQuery.sizeOf(context).height).clamp(0.0, 1.0),
      onVerticalDragStart: !live ? null : (_) => _lifting = true,
      onVerticalDragCancel: !live ? null : () => _drop(0),
      onVerticalDragEnd: !live ? null : (d) => _drop(-(d.primaryVelocity ?? 0) / MediaQuery.sizeOf(context).height),
      child: LayoutBuilder(
        builder: (_, box) => Row(
          children: [
            Expanded(
              child: Pressable(
                label: '正在播放：${t.name}，${t.artist}',
                scale: 0.98,
                onTap: () => _setOpen(true),
                child: Row(
                  children: [
                    const SizedBox(width: 7),
                    Opacity(
                      opacity: live ? 1 : 0,
                      child: Cover(t.cover, size: math.max(10, box.maxHeight - 14), radius: radiusTile),
                    ),
                    const SizedBox(width: 11),
                    Expanded(
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.center,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            t.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(color: look.text, fontSize: 15, fontWeight: FontWeight.w600),
                          ),
                          Text(
                            player.error.isEmpty ? t.artist : player.error,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(color: player.error.isEmpty ? look.faint : look.accent, fontSize: 12.5),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
            IconTap(player.playing ? CupertinoIcons.pause_fill : CupertinoIcons.play_fill, label: player.playing ? '暂停' : '播放', size: 24, haptic: true, onTap: player.toggle),
            IconTap(CupertinoIcons.forward_fill, label: '下一首', size: 22, haptic: true, onTap: player.next),
            const SizedBox(width: 8),
          ],
        ),
      ),
    );
  }

  Widget _tabRow(Look look, double f, double width) {
    final fold = f.clamp(0.0, 1.0);
    if (fold > 0.6) {
      return Pressable(
        label: '展开标签栏',
        onTap: () => _setFold(false),
        child: Center(
          child: Opacity(
            opacity: ((fold - 0.6) / 0.4).clamp(0.0, 1.0),
            child: Icon(_tabs[_tab].$1, size: 24, color: look.accent),
          ),
        ),
      );
    }
    return Opacity(
      opacity: (1 - fold / 0.6).clamp(0.0, 1.0),
      child: OverflowBox(
        maxWidth: math.max(width, 240),
        minWidth: math.max(width, 240),
        child: Row(
          children: [
            for (var i = 0; i < _tabs.length; i++)
              Expanded(
                child: Pressable(
                  label: _tabs[i].$2,
                  selected: i == _tab,
                  scale: 0.9,
                  haptic: true,
                  onTap: () => _select(i),
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Icon(_tabs[i].$1, size: 23, color: i == _tab ? look.accent : look.faint),
                      const SizedBox(height: 3),
                      Text(
                        _tabs[i].$2,
                        style: TextStyle(color: i == _tab ? look.accent : look.faint, fontSize: 11, fontWeight: FontWeight.w600),
                      ),
                    ],
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
