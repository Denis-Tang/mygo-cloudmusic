import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

class KernelError implements Exception {
  KernelError(this.message);
  final String message;
  @override
  String toString() => message;
}

const _kernel = MethodChannel('mygo/kernel');

/// Asks the Go kernel, which answers in JSON.
Future<dynamic> kernel(String method, [Map<String, Object?> args = const {}]) async {
  final String out;
  try {
    out = (await _kernel.invokeMethod<String>(method, jsonEncode(args)))!;
  } on PlatformException catch (e) {
    throw KernelError(e.message ?? '内核没有响应');
  }
  final reply = jsonDecode(out);
  if (reply is! Map) return reply;
  final error = reply['error'];
  if (error is String && error.isNotEmpty) throw KernelError(friendly(error));
  return reply['ok'];
}

/// Network failures of the kernel read as Go writes them: say them plainly.
String friendly(String error) {
  const network = ['dial tcp', 'no such host', 'timeout', 'Timeout', 'connection', 'EOF', 'unreachable'];
  if (network.any(error.contains)) return '网络不太顺畅，请稍后再试';
  if (error.contains('VIP 播放权限')) return '会员歌曲，登录会员账号后可听';
  return error.replaceFirst('当前内容无法完整播放：', '');
}

class Track {
  Track(this.json);
  final Map<String, dynamic> json;
  int get id => json['id'];
  String get name => json['name'] ?? '';
  String get artist => json['artist'] ?? '';
  String get album => json['album'] ?? '';
  String get cover => json['cover'] ?? '';
  Duration get duration => Duration(milliseconds: json['duration'] ?? 0);
  bool get playable => json['playable'] ?? true;
  int get albumId => json['albumId'] ?? 0;

  /// None for songs queued before these were kept.
  List<Artist> get artists => [for (final a in json['artists'] ?? const []) Artist(a)];
}

class Artist {
  Artist(Map<String, dynamic> j) : id = j['id'] ?? 0, name = j['name'] ?? '', cover = j['cover'] ?? '';
  final int id;
  final String name, cover;
}

class Album {
  Album(Map<String, dynamic> j)
    : id = j['id'],
      name = j['name'] ?? '',
      artist = j['artist'] ?? '',
      cover = j['cover'] ?? '',
      size = j['size'] ?? 0,
      at = DateTime.fromMillisecondsSinceEpoch(j['at'] ?? 0);
  Album.named(this.id, this.name, this.artist, this.cover) : size = 0, at = DateTime(1970);
  final int id, size;
  final String name, artist, cover;
  final DateTime at;
}

class Playlist {
  Playlist(Map<String, dynamic> j)
    : id = j['id'],
      name = j['name'] ?? '',
      cover = j['cover'] ?? '',
      count = j['trackCount'] ?? 0,
      liked = j['liked'] ?? false,
      saved = j['saved'] ?? false,
      creator = j['creator'] ?? '',
      creatorId = j['creatorId'] ?? 0,
      updated = j['updated'] ?? 0;
  final int id;
  final String name, cover, creator;
  final int count, creatorId;

  /// When its songs last changed, as NetEase counts time.
  final int updated;
  final bool liked, saved;

  bool get mine => creatorId != 0 && creatorId == session.uid;
}

class Word {
  const Word(this.text, this.start, this.end);
  final String text;
  final int start, end;
}

class LyricLine {
  LyricLine(Map<String, dynamic> j)
    : at = j['at'],
      text = j['text'] ?? '',
      trans = j['trans'] ?? '',
      timed = j['timed'] ?? false,
      words = [for (final w in j['words'] ?? const []) Word(w['t'], w['s'], w['e'])];
  final int at;
  final String text, trans;
  final bool timed;
  final List<Word> words;
}

List<Track> tracksOf(dynamic list) => [for (final t in list ?? const []) Track(t)];
List<Album> albumsOf(dynamic list) => [for (final a in list ?? const []) Album(a)];
List<Artist> artistsOf(dynamic list) => [for (final a in list ?? const []) Artist(a)];
List<Playlist> playlistsOf(dynamic list) => [for (final p in list ?? const []) Playlist(p)];

/// The line being sung at [ms], or -1 before the first.
int lineAt(List<LyricLine> lines, int ms) {
  var lo = 0, hi = lines.length;
  while (lo < hi) {
    final mid = (lo + hi) >> 1;
    if (lines[mid].at <= ms) {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  return lo - 1;
}

class Session extends ChangeNotifier {
  int? uid;
  String nickname = '', avatar = '';
  bool ready = false;
  final Set<int> liked = {};

  Future<void> load() async {
    try {
      final me = await kernel('account');
      if (me == null) {
        uid = null;
      } else {
        uid = me['userId'];
        nickname = me['nickname'] ?? '';
        avatar = (me['avatarUrl'] ?? '').replaceFirst('http://', 'https://');
        await _loadLiked();
      }
    } on KernelError {
      // Offline: what is cached still plays, and pages say what failed.
    }
    ready = true;
    notifyListeners();
  }

  Future<void> _loadLiked() async {
    final hearts = _hearts;
    final ids = await kernel('liked', {'id': uid});
    // One given meanwhile is newer than the answer.
    if (hearts != _hearts) return;
    liked
      ..clear()
      ..addAll([for (final id in ids ?? const []) id as int]);
  }

  /// Hearts given on another device.
  Future<void> refreshLiked() async {
    if (uid == null || _liking > 0) return;
    try {
      await _loadLiked();
      notifyListeners();
    } on KernelError {
      // Those known stand.
    }
  }

  int _liking = 0, _hearts = 0;

  Future<void> like(int id, bool on) async {
    _liking++;
    _hearts++;
    on ? liked.add(id) : liked.remove(id);
    notifyListeners();
    try {
      await kernel('like', {'id': id, 'like': on});
    } on KernelError {
      on ? liked.remove(id) : liked.add(id);
      notifyListeners();
      rethrow;
    } finally {
      _liking--;
    }
  }

  Future<void> logout() async {
    await kernel('logout');
    uid = null;
    liked.clear();
    notifyListeners();
  }
}

class PlayerState extends ChangeNotifier {
  PlayerState() {
    const EventChannel('mygo/player/events').receiveBroadcastStream().listen((e) => _receive(jsonDecode(e as String)), onError: (_) {});
  }

  static const _channel = MethodChannel('mygo/player');

  List<Track> queue = [];
  int index = -1;
  bool playing = false, sounding = false, shuffle = false;

  /// Whether the queue is the personal radio.
  bool radio = false;

  /// When the music pauses by itself.
  DateTime? sleepsAt;
  int repeat = 0;
  String level = 'exhigh', error = '';
  Duration duration = Duration.zero;
  int _position = 0;
  final _since = Stopwatch()..start();

  List<LyricLine>? lyrics;
  int? _lyricsOf;

  Track? get track => index >= 0 && index < queue.length ? queue[index] : null;

  /// Where the song is now, carried on from what the player last said.
  int get position {
    final at = _position + (sounding ? _since.elapsedMilliseconds : 0);
    final end = duration.inMilliseconds;
    return end > 0 ? at.clamp(0, end) : at;
  }

  void _receive(Map<String, dynamic> s) {
    if (s['queue'] != null) queue = tracksOf(s['queue']);
    index = s['index'];
    playing = s['playing'];
    sounding = s['sounding'];
    shuffle = s['shuffle'];
    repeat = s['repeat'];
    level = s['level'];
    radio = s['radio'] ?? false;
    final sleep = s['sleep'] ?? 0;
    sleepsAt = sleep > 0 ? DateTime.now().add(Duration(milliseconds: sleep)) : null;
    error = friendly(s['error']);
    _position = s['position'];
    _since.reset();
    final ms = s['duration'] as int;
    duration = ms > 0 ? Duration(milliseconds: ms) : track?.duration ?? Duration.zero;
    _loadLyrics();
    notifyListeners();
  }

  Future<void> _loadLyrics() async {
    final id = track?.id;
    if (id == _lyricsOf) return;
    _lyricsOf = id;
    lyrics = null;
    if (id == null) return;
    List<LyricLine> got;
    try {
      got = [
        for (final l in await kernel('lyrics', {'id': id}) ?? const []) LyricLine(l),
      ];
    } on KernelError {
      got = [];
    }
    if (_lyricsOf != id) return;
    lyrics = got;
    notifyListeners();
  }

  Future<void> _do(String method, [Object? args]) async {
    try {
      await _channel.invokeMethod(method, args);
    } on PlatformException {
      playing = sounding = false;
      error = '播放器没有响应，请再试一次';
      notifyListeners();
    }
  }

  /// Plays [tracks] from [at]. The interface shows the song at once, and the
  /// player's own word follows.
  void play(List<Track> tracks, int at, {bool shuffled = false, bool radio = false}) {
    queue = tracks;
    this.radio = radio;
    index = at;
    playing = true;
    sounding = false;
    error = '';
    _position = 0;
    duration = tracks[at].duration;
    _loadLyrics();
    notifyListeners();
    _do(
      'play',
      jsonEncode({
        'tracks': [for (final t in tracks) t.json],
        'index': at,
        'shuffle': shuffled,
        'radio': radio,
      }),
    );
  }

  void toggle() {
    _position = position;
    _since.reset();
    playing = !playing;
    if (!playing) sounding = false;
    notifyListeners();
    _do('toggle');
  }

  void next() => _do('next');
  void previous() => _do('previous');
  void jump(int i) => _do('jump', i);
  void remove(int i) => _do('remove', i);

  /// Pauses the music in [minutes], or no more with 0.
  void sleep(int minutes) => _do('sleep', minutes);

  /// Queues [tracks] after the song that plays, or last.
  void add(List<Track> tracks, {required bool next}) {
    if (queue.isEmpty) return play(tracks, 0);
    _do(
      'add',
      jsonEncode({
        'tracks': [for (final t in tracks) t.json],
        'next': next,
      }),
    );
  }

  void setShuffle(bool on) => _do('shuffle', on);
  void setLevel(String l) => _do('level', l);
  void cycleRepeat() => _do('repeat', const [2, 0, 1][repeat]);

  void seek(int ms) {
    _position = ms;
    _since.reset();
    notifyListeners();
    _do('seek', ms);
  }
}

/// The qualities songs stream at, from the lowest, named as on the desktop.
const levels = {'standard': '标准', 'higher': '较高', 'exhigh': '极高', 'lossless': '无损', 'hires': 'Hi-Res', 'jymaster': '超清母带'};

/// What the listener chose in the settings, kept by the app around this.
class Settings extends ChangeNotifier {
  static const _channel = MethodChannel('mygo/settings');
  Map<String, dynamic> _all = {};

  /// system, light or dark.
  String get theme => _all['theme'] ?? 'system';
  bool get translation => _all['translation'] ?? true;
  bool get byDate => _all['byDate'] ?? true;
  bool get byAI => _all['byAI'] ?? true;
  bool get agents => _all['agents'] ?? true;
  int get cacheMB => _all['cacheMB'] ?? 1024;

  Future<void> load() async {
    try {
      _all = jsonDecode((await _channel.invokeMethod<String>('all'))!);
      notifyListeners();
    } on Exception {
      // The defaults stand.
    }
  }

  void set(String name, Object value) {
    _all[name] = value;
    notifyListeners();
    _channel.invokeMethod('set', [name, value]).ignore();
  }

  Future<int> songsKept() async => await _channel.invokeMethod<int>('kept') ?? 0;
  Future<void> forgetSongs() => _channel.invokeMethod('forget');
  Future<String> version() async => await _channel.invokeMethod<String>('version') ?? '';
}

final settings = Settings();
final session = Session();
final player = PlayerState();
