import 'dart:convert';

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mygomusic/api.dart';
import 'package:mygomusic/cover.dart';
import 'package:mygomusic/main.dart';
import 'package:mygomusic/now_playing.dart';

final calls = <MethodCall>[];

Map<String, dynamic> song(int i) => {'id': i, 'name': '歌$i', 'artist': '歌手$i', 'album': '', 'cover': '', 'duration': 200000, 'playable': true};

/// A phone or tablet whose kernel gives forty songs a list and no covers.
Future<void> start(WidgetTester t, Size size) async {
  t.view
    ..physicalSize = size
    ..devicePixelRatio = 1;
  addTearDown(t.view.reset);
  calls.clear();
  final m = t.binding.defaultBinaryMessenger;
  m.setMockMethodCallHandler(const MethodChannel('mygo/kernel'), (c) async {
    final ok = switch (c.method) {
      'daily' => [for (var i = 1; i <= 40; i++) song(i)],
      'featured' => [
        for (var i = 1; i <= 12; i++) {'id': i, 'name': '歌单$i', 'cover': ''},
      ],
      'lyrics' => [],
      _ => null,
    };
    return jsonEncode({'ok': ok});
  });
  m.setMockMethodCallHandler(const MethodChannel('mygo/player'), (c) async {
    calls.add(c);
    return null;
  });
  player
    ..queue = []
    ..index = -1
    ..playing = false;
  await t.pumpWidget(const MusicApp());
  await session.load();
  await t.pumpAndSettle();
}

Finder label(String s) => find.byWidgetPredicate((w) => w is Semantics && w.properties.label == s);

void main() {
  // The sung line is the last one begun, and none before the first.
  test('line at a time', () {
    final lines = [
      for (final at in [1000, 2000, 2000, 5000]) LyricLine({'at': at}),
    ];
    expect(
      [
        for (final ms in [0, 1000, 1999, 2000, 4999, 9000]) lineAt(lines, ms),
      ],
      [-1, 0, 0, 2, 2, 3],
    );
  });

  // White text stays readable over any cover: its color is never light, and
  // plain covers and none do not break it.
  test('cover color is deep', () {
    for (final px in [
      <int>[],
      [255, 255, 255, 255],
      [0, 0, 0, 255],
      [255, 240, 0, 255],
      [250, 200, 210, 255],
    ]) {
      expect(mainColor(px).computeLuminance(), lessThan(0.19), reason: '$px');
    }
  });

  // On a phone, going down a page folds the tabs into one button beside what
  // plays; going back up, or a tap on it, brings them back.
  testWidgets('tabs fold as a page scrolls', (t) async {
    await start(t, const Size(390, 844));
    await t.tap(label('播放每日推荐'));
    await t.pumpAndSettle();
    expect(label('搜索'), findsOneWidget);
    await t.drag(find.byType(CustomScrollView).first, const Offset(0, -300));
    await t.pumpAndSettle();
    expect(label('展开标签栏'), findsOneWidget);
    expect(label('搜索'), findsNothing);
    await t.tap(label('展开标签栏'));
    await t.pumpAndSettle();
    expect(label('搜索'), findsOneWidget);
    await t.drag(find.byType(CustomScrollView).first, const Offset(0, -200));
    await t.pumpAndSettle();
    await t.drag(find.byType(CustomScrollView).first, const Offset(0, 80));
    await t.pumpAndSettle();
    expect(label('搜索'), findsOneWidget);
  });

  // Where height is short the tabs rest folded, and still open to change page.
  testWidgets('tabs rest folded on a phone on its side', (t) async {
    await start(t, const Size(844, 390));
    expect(label('搜索'), findsNothing);
    await t.tap(label('展开标签栏'));
    await t.pumpAndSettle();
    await t.tap(label('搜索'));
    await t.pumpAndSettle();
    expect(find.byType(CupertinoSearchTextField), findsOneWidget);
    expect(label('搜索'), findsNothing);
  });

  // A quality chosen on the playing page is the one the player is told.
  testWidgets('quality is chosen', (t) async {
    await start(t, const Size(390, 844));
    await t.tap(label('播放每日推荐'));
    await t.pumpAndSettle();
    await t.tap(label('正在播放：歌1，歌手1'));
    await t.pumpAndSettle();
    await t.tap(label('音质：极高'));
    await t.pumpAndSettle();
    await t.tap(find.text('无损'));
    await t.pumpAndSettle();
    expect(calls.last.method, 'level');
    expect(calls.last.arguments, 'lossless');
  });

  // A slow drag that stops half way leaves the page open or closed, never
  // between: the bar once went from under the finger as the page showed.
  testWidgets('playing page follows a slow drag', (t) async {
    await start(t, const Size(390, 844));
    await t.tap(label('播放每日推荐'));
    await t.pumpAndSettle();
    for (final (steps, opens) in [(4, false), (20, true)]) {
      final g = await t.startGesture(t.getCenter(label('正在播放：歌1，歌手1')));
      for (var i = 0; i < steps; i++) {
        await g.moveBy(const Offset(0, -25));
        await t.pump(const Duration(milliseconds: 100));
      }
      await t.pump(const Duration(seconds: 1));
      await g.up();
      await t.pumpAndSettle();
      expect(find.byType(NowPlaying), opens ? findsOneWidget : findsNothing);
      if (opens) expect(t.getTopLeft(find.byType(NowPlaying)), Offset.zero);
    }
  });

  // The playing page opens from the bar, and closes by a drag down and by back.
  testWidgets('playing page opens and closes', (t) async {
    await start(t, const Size(390, 844));
    await t.tap(label('播放每日推荐'));
    await t.pumpAndSettle();
    final bar = label('正在播放：歌1，歌手1');
    for (final close in [() => t.dragFrom(const Offset(195, 60), const Offset(0, 500)), () => t.binding.handlePopRoute(), () => t.tap(label('收起'))]) {
      await t.tap(bar);
      await t.pumpAndSettle();
      expect(find.byType(NowPlaying), findsOneWidget);
      await close();
      await t.pumpAndSettle();
      expect(find.byType(NowPlaying), findsNothing);
    }
  });

  // The song seeks once, as the finger lifts.
  testWidgets('scrubber seeks on release', (t) async {
    await start(t, const Size(390, 844));
    await t.tap(label('播放每日推荐'));
    await t.pumpAndSettle();
    await t.tap(label('正在播放：歌1，歌手1'));
    await t.pumpAndSettle();
    final line = t.getRect(find.byType(Scrubber));
    final g = await t.startGesture(Offset(line.left + 1, line.top + 13));
    for (var i = 0; i < 10; i++) {
      await g.moveBy(Offset(line.width / 20, 0));
      await t.pump();
    }
    expect(calls.where((c) => c.method == 'seek'), isEmpty);
    await g.up();
    await t.pumpAndSettle();
    final ms = calls.singleWhere((c) => c.method == 'seek').arguments as int;
    expect(ms, inInclusiveRange(80000, 105000));
  });

  // Nothing overflows on phones and tablets, upright, sideways or split,
  // with larger text too.
  for (final size in const [Size(360, 640), Size(390, 844), Size(844, 390), Size(826, 1239), Size(1239, 826), Size(600, 826)]) {
    testWidgets('fits ${size.width.toInt()}x${size.height.toInt()}', (t) async {
      t.platformDispatcher.textScaleFactorTestValue = 1.3;
      addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
      await start(t, size);
      await t.tap(label('播放每日推荐'));
      await t.pumpAndSettle();
      await t.tap(label('正在播放：歌1，歌手1'));
      await t.pumpAndSettle();
      expect(find.byType(NowPlaying), findsOneWidget);
    });
  }
}
