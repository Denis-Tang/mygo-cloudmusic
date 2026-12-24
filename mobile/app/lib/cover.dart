import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter/foundation.dart';

import 'motion.dart';

String sized(String url, int px) => url.isEmpty ? '' : '$url?param=${px}y$px';

/// Sizes NetEase is asked for, few so that lists and cards share pictures.
int coverSize(double points, double ratio) {
  final px = points * ratio;
  for (final size in const [160, 360, 480]) {
    if (px <= size) return size;
  }
  return 800;
}

/// A cover from the device, or else from NetEase and then kept there.
class CoverImage extends ImageProvider<CoverImage> {
  const CoverImage(this.url);
  final String url;

  @override
  Future<CoverImage> obtainKey(ImageConfiguration configuration) => SynchronousFuture(this);

  @override
  ImageStreamCompleter loadImage(CoverImage key, ImageDecoderCallback decode) => OneFrameImageStreamCompleter(_load(decode));

  Future<ImageInfo> _load(ImageDecoderCallback decode) async {
    final codec = await decode(await ui.ImmutableBuffer.fromUint8List(await _bytes(url)));
    final image = (await codec.getNextFrame()).image;
    codec.dispose();
    return ImageInfo(image: image);
  }

  @override
  bool operator ==(Object other) => other is CoverImage && other.url == url;
  @override
  int get hashCode => url.hashCode;
}

/// Readies covers about to scroll into view, as Apple's lists prepare cells
/// before they show. Not while they fly past, which nobody sees.
void readyCovers(BuildContext context, Iterable<String> urls, double size) {
  if (Scrollable.recommendDeferredLoadingForContext(context)) return;
  final px = coverSize(size, MediaQuery.devicePixelRatioOf(context));
  for (final url in urls) {
    if (url.isEmpty) continue;
    final image = CoverImage(sized(url, px));
    if (imageCache.containsKey(image)) continue;
    final stream = image.resolve(ImageConfiguration.empty);
    late final ImageStreamListener done;
    done = ImageStreamListener((info, _) {
      info.dispose();
      stream.removeListener(done);
    }, onError: (_, _) => stream.removeListener(done));
    stream.addListener(done);
  }
}

/// A picture in Apple's rounded square. It is painted in one go: a clip and a
/// fading layer for each made a grid's frames late as it scrolled.
class Cover extends StatefulWidget {
  const Cover(this.url, {super.key, required this.size, this.radius = radiusCover});
  final String url;
  final double size, radius;

  @override
  State<Cover> createState() => _CoverState();
}

class _CoverState extends State<Cover> with SingleTickerProviderStateMixin {
  late final _near = DisposableBuildContext<_CoverState>(this);
  late final _fade = AnimationController(vsync: this, duration: const Duration(milliseconds: 180), value: 1);
  late final _listener = ImageStreamListener(_show, onError: _fail);
  ImageStream? _stream;
  ImageInfo? _info;
  CoverImage? _asked;
  bool _none = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _ask();
  }

  @override
  void didUpdateWidget(Cover old) {
    super.didUpdateWidget(old);
    _ask();
  }

  void _ask() {
    final url = widget.url.isEmpty ? '' : sized(widget.url, coverSize(widget.size, MediaQuery.devicePixelRatioOf(context)));
    if (url == _asked?.url) return;
    _stream?.removeListener(_listener);
    _stream = null;
    _asked = CoverImage(url);
    _none = url.isEmpty;
    if (_none) {
      _info?.dispose();
      _info = null;
      return;
    }
    _stream = ScrollAwareImageProvider<CoverImage>(context: _near, imageProvider: _asked!).resolve(ImageConfiguration.empty)..addListener(_listener);
  }

  void _show(ImageInfo info, bool sync) {
    // One already there gives way at once: only an empty square fades.
    if (_info == null && !sync) _fade.forward(from: 0);
    _info?.dispose();
    _info = info;
    _none = false;
    if (mounted && !sync) setState(() {});
  }

  void _fail(Object e, StackTrace? _) {
    debugPrint('cover: $e');
    if (mounted) setState(() => _none = _info == null);
  }

  @override
  void dispose() {
    _stream?.removeListener(_listener);
    _info?.dispose();
    _near.dispose();
    _fade.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return CustomPaint(
      painter: _CoverPainter(_info?.image, _fade, widget.radius, Color.alphaBlend(look.press, look.panel)),
      child: SizedBox.square(
        dimension: widget.size,
        child: _none
            ? Center(
                child: Icon(CupertinoIcons.music_note, size: widget.size * 0.32, color: look.faint),
              )
            : null,
      ),
    );
  }
}

class _CoverPainter extends CustomPainter {
  _CoverPainter(this.image, this.fade, this.radius, this.empty) : super(repaint: fade);
  final ui.Image? image;
  final Animation<double> fade;
  final double radius;
  final Color empty;

  @override
  void paint(Canvas canvas, Size size) {
    final shape = RSuperellipse.fromRectAndRadius(Offset.zero & size, Radius.circular(radius));
    final image = this.image;
    if (image == null || fade.value < 1) canvas.drawRSuperellipse(shape, Paint()..color = empty);
    if (image == null) return;
    final k = math.max(size.width / image.width, size.height / image.height);
    final m = Matrix4.identity()
      ..translateByDouble((size.width - image.width * k) / 2, (size.height - image.height * k) / 2, 0, 1)
      ..scaleByDouble(k, k, 1, 1);
    canvas.drawRSuperellipse(
      shape,
      Paint()
        ..color = Color.fromRGBO(0, 0, 0, fade.value)
        ..shader = ui.ImageShader(image, TileMode.clamp, TileMode.clamp, m.storage, filterQuality: FilterQuality.medium),
    );
  }

  @override
  bool shouldRepaint(_CoverPainter old) => old.image != image || old.radius != radius || old.empty != empty;
}

final _tints = <String, Future<Color>>{};

/// A cover's main color, deep enough for white text over it.
Future<Color> tintOf(String url) {
  if (_tints.length > 200) _tints.remove(_tints.keys.first);
  return _tints[url] ??= _tint(url).onError((_, _) {
    _tints.remove(url);
    return const Color(0xFF3A3A44);
  });
}

Future<Color> _tint(String url) async {
  final data = await _bytes(sized(url, 160));
  final codec = await ui.instantiateImageCodec(data, targetWidth: 24, targetHeight: 24);
  final image = (await codec.getNextFrame()).image;
  final px = (await image.toByteData())!.buffer.asUint8List();
  image.dispose();
  return mainColor(px);
}

/// Weighs the hues of RGBA pixels by how colorful they are, takes the
/// heaviest, and settles its lightness.
Color mainColor(List<int> px) {
  final weight = List.filled(13, 0.0), r = List.filled(13, 0.0), g = List.filled(13, 0.0), b = List.filled(13, 0.0);
  for (var i = 0; i + 3 < px.length; i += 4) {
    final c = HSLColor.fromColor(Color.fromARGB(255, px[i], px[i + 1], px[i + 2]));
    final vivid = c.saturation * (1 - (2 * c.lightness - 1).abs());
    final at = vivid < 0.08 ? 12 : (c.hue / 30).floor() % 12;
    final w = at == 12 ? 0.05 : vivid;
    weight[at] += w;
    r[at] += px[i] * w;
    g[at] += px[i + 1] * w;
    b[at] += px[i + 2] * w;
  }
  var best = 0;
  for (var i = 1; i < 13; i++) {
    if (weight[i] > weight[best]) best = i;
  }
  final w = weight[best];
  if (w == 0) return const Color(0xFF3A3A44);
  final c = HSLColor.fromColor(Color.fromARGB(255, r[best] ~/ w, g[best] ~/ w, b[best] ~/ w));
  var out = c.withLightness(c.lightness.clamp(0.24, 0.36)).withSaturation(c.saturation.clamp(0.0, 0.62));
  // Yellows and greens look lighter than their lightness says.
  while (out.toColor().computeLuminance() > 0.18) {
    out = out.withLightness(out.lightness * 0.94);
  }
  return out.toColor();
}

final _mists = <String, Future<ui.Image>>{};

/// A cover blurred to color, small and made once: blurring the whole page as
/// it grows takes longer than a frame.
Future<ui.Image> mistOf(String url) {
  if (_mists.length > 8) _mists.remove(_mists.keys.first);
  return _mists[url] ??= _mist(url)
    ..onError((e, _) {
      _mists.remove(url);
      throw e!;
    }).ignore();
}

Future<ui.Image> _mist(String url) async {
  const n = 96.0;
  final codec = await ui.instantiateImageCodec(await _bytes(sized(url, 160)), targetWidth: 96, targetHeight: 96);
  final cover = (await codec.getNextFrame()).image;
  final out = ui.PictureRecorder();
  final canvas = Canvas(out)..clipRect(const Rect.fromLTWH(0, 0, n, n));
  canvas.drawImage(cover, Offset.zero, Paint()..imageFilter = ui.ImageFilter.blur(sigmaX: 7, sigmaY: 7, tileMode: TileMode.clamp));
  final picture = out.endRecording();
  final image = await picture.toImage(96, 96);
  picture.dispose();
  cover.dispose();
  return image;
}

final _http = HttpClient()..maxConnectionsPerHost = 6;

/// Where covers stay on the device. The system may empty it.
final _kept = Directory('${Directory.systemTemp.path}/covers');

Future<Uint8List> _bytes(String url) async {
  final uri = Uri.parse(url);
  final file = File('${_kept.path}/${uri.pathSegments.join('_')}_${uri.query}'.replaceAll(RegExp(r'[=?&%]'), '_'));
  try {
    final had = await file.readAsBytes();
    if (had.isNotEmpty) return had;
  } on FileSystemException {
    // Not kept yet.
  }
  final res = await (await _http.getUrl(uri)).close();
  if (res.statusCode != 200) throw HttpException('${res.statusCode}');
  final out = BytesBuilder(copy: false);
  await res.forEach(out.add);
  final got = out.takeBytes();
  _keep(file, got).ignore();
  return got;
}

/// Written aside and then named, so that half a cover is never read.
Future<void> _keep(File file, Uint8List bytes) async {
  await _kept.create(recursive: true);
  final part = File('${file.path}.${bytes.hashCode}.part');
  await part.writeAsBytes(bytes);
  await part.rename(file.path);
}

/// Lets the oldest covers go once they take more than [most] bytes.
Future<void> trimCovers([int most = 200 << 20]) async {
  if (!await _kept.exists()) return;
  final all = <(File, FileStat)>[];
  await for (final f in _kept.list()) {
    if (f is File) all.add((f, await f.stat()));
  }
  var size = all.fold(0, (n, f) => n + f.$2.size);
  if (size <= most) return;
  all.sort((a, b) => a.$2.modified.compareTo(b.$2.modified));
  for (final (f, stat) in all) {
    if (size <= most * 0.8) break;
    await f.delete();
    size -= stat.size;
  }
}
