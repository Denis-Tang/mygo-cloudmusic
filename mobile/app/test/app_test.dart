import 'dart:convert';

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mygomusic/api.dart';
import 'package:mygomusic/cover.dart';
import 'package:mygomusic/library.dart';
import 'package:mygomusic/main.dart';
import 'package:mygomusic/now_playing.dart';
import 'package:mygomusic/settings_page.dart';

final calls = <MethodCall>[];

/// What the kernel was asked, with its arguments.
final asked = <(String, Map<String, dynamic>)>[];

Map<String, dynamic> song(int i) => {'id': i, 'name': '歌$i', 'artist': '歌手$i', 'album': '', 'cover': '', 'duration': 200000, 'playable': true};

/// What another device made of the listener's own playlist.
Map<String, dynamic>? elsewhere;

/// A phone or tablet whose kernel gives forty songs a list and no covers.
/// Signed in, the listener has liked songs, a playlist and a saved one.
Future<void> start(WidgetTester t, Size size, {bool signedIn = false}) async {
  t.view
    ..physicalSize = size
    ..devicePixelRatio = 1;
  addTearDown(t.view.reset);
  calls.clear();
  asked.clear();
  elsewhere = null;
  final m = t.binding.defaultBinaryMessenger;
  m.setMockMethodCallHandler(const MethodChannel('mygo/kernel'), (c) async {
    asked.add((c.method, jsonDecode(c.arguments)));
    if (c.method == 'addSong' && jsonDecode(c.arguments)['song'] == 2) return jsonEncode({'error': '这首歌已经在歌单里了'});
    final ok = switch (c.method) {
      'daily' => [for (var i = 1; i <= 40; i++) song(i)],
      'account' when signedIn => {'userId': 7, 'nickname': '听众', 'avatarUrl': ''},
      'mine' => [
        {'id': 1, 'name': '听众喜欢的音乐', 'liked': true, 'creatorId': 7, 'trackCount': 3},
        elsewhere ?? {'id': 2, 'name': '自己的', 'creatorId': 7, 'trackCount': 2},
        {'id': 3, 'name': '别人的', 'creatorId': 8, 'creator': '某人', 'saved': true},
      ],
      'playlist' => {
        'playlist': {'id': 2, 'name': '自己的', 'creatorId': 7, 'trackCount': 2},
        'tracks': [song(1), song(2)],
      },
      'makePlaylist' => {'id': 9, 'name': jsonDecode(c.arguments)['title']},
      'album' => {
        'album': {'id': 5, 'name': '一张专辑', 'artist': '歌手1', 'at': 0},
        'tracks': [song(1)],
      },
      'look' => [
        {'id': 5, 'name': '一张专辑', 'artist': '歌手1'},
      ],
      'albums' => [
        if (asked.any((a) => a.$1 == 'collectAlbum' && a.$2['on'])) {'id': 5, 'name': '一张专辑'},
      ],
      'featured' || 'recommend' => [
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
  lists.clear();
  if (signedIn) await lists.load();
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

  // A song is kept in the playlist chosen, and where NetEase refuses, the
  // listener is told why.
  testWidgets('song is kept in a playlist', (t) async {
    await start(t, const Size(390, 844), signedIn: true);
    await t.tap(label('每日推荐'));
    await t.pumpAndSettle();
    for (final (i, says) in [(1, '已收藏到「自己的」'), (2, '这首歌已经在歌单里了')]) {
      await t.tap(label('歌$i的更多操作'));
      await t.pumpAndSettle();
      await t.tap(label('收藏到歌单'));
      await t.pumpAndSettle();
      expect(label('别人的'), findsNothing);
      await t.tap(label('自己的'));
      await t.pumpAndSettle();
      expect(asked.lastWhere((a) => a.$1 == 'addSong').$2, {'id': 2, 'song': i});
      expect(find.text(says), findsOneWidget);
      await t.pump(const Duration(seconds: 2));
    }
  });

  // A playlist made from a song's menu has that song in it; with no name, or
  // the sheet closed, none is made.
  testWidgets('playlist is made for a song', (t) async {
    await start(t, const Size(390, 844), signedIn: true);
    await t.tap(label('每日推荐'));
    await t.pumpAndSettle();
    await t.tap(label('歌1的更多操作'));
    await t.pumpAndSettle();
    await t.tap(label('收藏到歌单'));
    await t.pumpAndSettle();
    await t.tap(label('新建歌单'));
    await t.pumpAndSettle();
    await t.enterText(find.byType(CupertinoTextField), '  ');
    await t.tap(label('完成'));
    await t.pumpAndSettle();
    expect(asked.where((a) => a.$1 == 'makePlaylist'), isEmpty);
    await t.enterText(find.byType(CupertinoTextField), ' 夜里听 ');
    await t.tap(label('完成'));
    await t.pumpAndSettle();
    expect(asked.singleWhere((a) => a.$1 == 'makePlaylist').$2, {'title': '夜里听'});
    expect(asked.singleWhere((a) => a.$1 == 'addSong').$2, {'id': 9, 'song': 1});
    expect(find.text('已收藏到「夜里听」'), findsOneWidget);
    await t.pump(const Duration(seconds: 2));
    // NetEase's own list, which does not have it yet, is not waited for.
    await t.tap(label('我的'));
    await t.pumpAndSettle();
    expect(label('夜里听，1 首'), findsOneWidget);
  });

  // Someone else's playlist and an album are saved by their button, which
  // then lets them go again.
  testWidgets('playlist and album are saved', (t) async {
    await start(t, const Size(390, 844), signedIn: true);
    await t.tap(label('搜索'));
    await t.pumpAndSettle();
    await t.enterText(find.byType(CupertinoSearchTextField), '专辑');
    await t.tap(find.text('专辑').last);
    await t.pumpAndSettle();
    await t.tap(label('一张专辑，歌手1'));
    await t.pumpAndSettle();
    for (final on in [true, false]) {
      await t.tap(label(on ? '收藏' : '已收藏'));
      await t.pumpAndSettle();
      expect(asked.lastWhere((a) => a.$1 == 'collectAlbum').$2, {'id': 5, 'on': on});
      if (on) expect(label('已收藏'), findsOneWidget);
      await t.pump(const Duration(seconds: 2));
    }
  });

  // A song taken out of a playlist leaves its list; one of someone else's
  // cannot be.
  testWidgets('song is taken out of a playlist', (t) async {
    await start(t, const Size(390, 844), signedIn: true);
    await t.tap(label('我的'));
    await t.pumpAndSettle();
    // Those saved from others are looked at apart.
    expect(label('别人的，某人'), findsNothing);
    await t.tap(find.text('我收藏的 1'));
    await t.pumpAndSettle();
    expect(label('自己的，2 首'), findsNothing);
    expect(label('别人的，某人'), findsOneWidget);
    await t.tap(find.text('我创建的 1'));
    await t.pumpAndSettle();
    await t.tap(label('自己的，2 首'));
    await t.pumpAndSettle();
    await t.tap(label('歌1的更多操作'));
    await t.pumpAndSettle();
    await t.tap(label('从歌单中移除'));
    await t.pumpAndSettle();
    expect(asked.where((a) => a.$1 == 'takeSongAway').single.$2, {'id': 2, 'song': 1});
    expect(label('歌1，歌手1'), findsNothing);
    expect(label('歌2，歌手2'), findsOneWidget);
    await t.pump(const Duration(seconds: 2));
  });

  // A playlist deleted on another device is gone as the app comes back to the
  // screen, and its page is left; one with a new song shows it.
  testWidgets('changes on other devices show', (t) async {
    await start(t, const Size(390, 844), signedIn: true);
    void come() {
      forgetLook();
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    }

    await t.tap(label('我的'));
    await t.pumpAndSettle();
    await t.tap(label('自己的，2 首'));
    await t.pumpAndSettle();
    int loads() => asked.where((a) => a.$1 == 'playlist').length;
    final before = loads();
    come();
    await t.pumpAndSettle();
    expect(loads(), before);
    elsewhere = {'id': 2, 'name': '自己的', 'creatorId': 7, 'trackCount': 3};
    come();
    await t.pumpAndSettle();
    expect(loads(), before + 1);
    expect(find.byType(PlaylistPage), findsOneWidget);
    elsewhere = {'id': 4, 'name': '电脑上建的', 'creatorId': 7, 'trackCount': 0};
    come();
    await t.pumpAndSettle();
    expect(find.byType(PlaylistPage), findsNothing);
    expect(label('自己的，3 首'), findsNothing);
    expect(label('电脑上建的，0 首'), findsOneWidget);
    await t.pump(const Duration(seconds: 2));
  });

  // A song goes after the one that plays from its menu.
  testWidgets('song is queued next', (t) async {
    await start(t, const Size(390, 844));
    await t.tap(label('播放每日推荐'));
    await t.pumpAndSettle();
    await t.tap(label('每日推荐'));
    await t.pumpAndSettle();
    await t.tap(label('歌3的更多操作'));
    await t.pumpAndSettle();
    await t.tap(label('下一首播放'));
    await t.pumpAndSettle();
    expect(calls.last.method, 'add');
    final a = jsonDecode(calls.last.arguments);
    expect([a['next'], a['tracks'].single['id']], [true, 3]);
    await t.pump(const Duration(seconds: 2));
  });

  // A sheet follows the finger: a short drag springs back, a long one or a
  // flick closes it, and closing it chooses nothing.
  testWidgets('sheet closes by a drag down', (t) async {
    await start(t, const Size(390, 844));
    await t.tap(label('播放每日推荐'));
    await t.pumpAndSettle();
    await t.tap(label('正在播放：歌1，歌手1'));
    await t.pumpAndSettle();
    calls.clear();
    for (final (dy, stays) in [(40.0, true), (300.0, false)]) {
      if (find.text('标准').evaluate().isEmpty) await t.tap(label('音质：极高'));
      await t.pumpAndSettle();
      await t.timedDrag(find.text('音质'), Offset(0, dy), const Duration(milliseconds: 800));
      await t.pumpAndSettle();
      expect(find.text('标准'), stays ? findsOneWidget : findsNothing);
    }
    expect(calls, isEmpty);
    expect(find.byType(NowPlaying), findsOneWidget);
  });

  // Turning a filter off is kept, and the day's songs are asked for again
  // without it.
  testWidgets('filter is turned off', (t) async {
    final kept = <Object?>[];
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('mygo/settings'), (c) async {
      if (c.method == 'set') kept.add(c.arguments);
      return null;
    });
    await start(t, const Size(390, 1600));
    await t.tap(label('设置'));
    await t.pumpAndSettle();
    await t.tap(find.descendant(of: label('拦截 AI 歌曲'), matching: find.byType(CupertinoSwitch)));
    await t.pumpAndSettle();
    expect(kept, [
      ['byAI', false],
    ]);
    expect(asked.lastWhere((a) => a.$1 == 'daily').$2, {'byDate': true, 'byAI': false});
    settings.set('byAI', true);
    await t.pumpAndSettle();
  });

  // There is one way to the settings upright, on its side and with the
  // sidebar folded, where there were two; and turning the tablet with them
  // open keeps them.
  testWidgets('settings are found once and stay as the tablet turns', (t) async {
    const upright = Size(826, 1239), side = Size(1239, 826);
    await start(t, upright);
    expect(label('设置').hitTestable(), findsOneWidget);
    t.view.physicalSize = side;
    await t.pumpAndSettle();
    expect(label('设置').hitTestable(), findsOneWidget);
    await t.tap(label('收起侧栏'));
    await t.pumpAndSettle();
    await t.tap(label('设置').hitTestable());
    await t.pumpAndSettle();
    expect(find.byType(SettingsPage), findsOneWidget);
    t.view.physicalSize = upright;
    await t.pumpAndSettle();
    expect(find.byType(SettingsPage), findsOneWidget);
    await t.tap(label('关闭').last);
    await t.pumpAndSettle();
    expect(find.byType(SettingsPage), findsNothing);
  });

  // Nothing overflows on phones and tablets, upright, sideways or split,
  // with larger text too.
  for (final size in const [Size(360, 640), Size(390, 844), Size(844, 390), Size(826, 1239), Size(1239, 826), Size(600, 826)]) {
    testWidgets('fits ${size.width.toInt()}x${size.height.toInt()}', (t) async {
      t.platformDispatcher.textScaleFactorTestValue = 1.3;
      addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
      await start(t, size, signedIn: true);
      for (final tab in ['我的', '首页']) {
        if (label(tab).evaluate().isEmpty) await t.tap(label('展开标签栏'));
        await t.pumpAndSettle();
        await t.tap(label(tab));
        await t.pumpAndSettle();
      }
      await t.tap(label('设置').first);
      await t.pumpAndSettle();
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      await t.tap(label('播放每日推荐'));
      await t.pumpAndSettle();
      await t.tap(label('正在播放：歌1，歌手1'));
      await t.pumpAndSettle();
      expect(find.byType(NowPlaying), findsOneWidget);
      await t.tap(label('更多'));
      await t.pumpAndSettle();
      expect(find.text('评论'), findsOneWidget);
    });
  }
}
