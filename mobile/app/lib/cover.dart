import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:cupertino_ui/cupertino_ui.dart';

import 'motion.dart';

String sized(String url, int px) => url.isEmpty ? '' : '$url?param=${px}y$px';

/// Sizes NetEase is asked for, few so that lists and cards share pictures.
int coverSize(double points, double ratio) {
  final px = points * ratio;
  return px <= 160
      ? 160
      : px <= 360
      ? 360
      : 800;
}

class Cover extends StatelessWidget {
  const Cover(this.url, {super.key, required this.size, this.radius = radiusCover});
  final String url;
  final double size, radius;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    final empty = ColoredBox(
      color: Color.alphaBlend(look.press, look.panel),
      child: Center(
        child: Icon(CupertinoIcons.music_note, size: size * 0.32, color: look.faint),
      ),
    );
    return ClipPath(
      clipper: ShapeBorderClipper(shape: corners(radius)),
      child: SizedBox.square(
        dimension: size,
        child: url.isEmpty
            ? empty
            : Image.network(
                sized(url, coverSize(size, MediaQuery.devicePixelRatioOf(context))),
                fit: BoxFit.cover,
                gaplessPlayback: true,
                excludeFromSemantics: true,
                errorBuilder: (_, e, _) {
                  debugPrint('cover: $e');
                  return empty;
                },
                frameBuilder: (_, child, frame, sync) => sync
                    ? child
                    : Stack(
                        fit: StackFit.expand,
                        children: [
                          empty,
                          AnimatedOpacity(opacity: frame == null ? 0 : 1, duration: const Duration(milliseconds: 220), child: child),
                        ],
                      ),
              ),
      ),
    );
  }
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

final _http = HttpClient();

Future<Uint8List> _bytes(String url) async {
  final res = await (await _http.getUrl(Uri.parse(url))).close();
  if (res.statusCode != 200) throw HttpException('${res.statusCode}');
  final out = BytesBuilder(copy: false);
  await res.forEach(out.add);
  return out.takeBytes();
}
