import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter/physics.dart';
import 'package:flutter/services.dart';

/// The desktop's springs, each a duration and a bounce as SwiftUI names them.
SpringDescription spring(int ms, double bounce) => SpringDescription.withDurationAndBounce(
  duration: Duration(milliseconds: ms),
  bounce: bounce,
);

final switchSpring = spring(280, 0.08);
final barSpring = spring(360, 0);
final playingSpring = spring(460, 0.06);
final coverSpring = spring(520, 0.12);
final pressSpring = spring(300, 0.25);

/// The desktop's corners (ui_kit.go).
const radiusTile = 8.0, radiusCover = 12.0, radiusCard = 18.0, radiusPanel = 22.0;

/// Apple's continuous corners.
RoundedSuperellipseBorder corners(double r, [BorderSide side = BorderSide.none]) => RoundedSuperellipseBorder(borderRadius: BorderRadius.circular(r), side: side);

extension Springs on AnimationController {
  /// Springs to [to], going on from where it is and how fast it moves, so a
  /// finger or another tap can turn it around at any time.
  TickerFuture springTo(double to, SpringDescription s, {double? velocity}) => animateWith(SpringSimulation(s, value, to, velocity ?? this.velocity, snapToEnd: true));
}

/// Gives under the finger: smaller and dimmer at once as it lands, springing
/// back as it lifts, and let off as the finger slides away.
class Pressable extends StatefulWidget {
  const Pressable({super.key, required this.child, required this.onTap, this.label, this.scale = 0.96, this.haptic = false, this.selected, this.group = false});
  final Widget child;
  final VoidCallback? onTap;
  final String? label;
  final double scale;
  final bool haptic;
  final bool? selected;

  /// Whether buttons inside stay to be found by a screen reader.
  final bool group;

  @override
  State<Pressable> createState() => _PressableState();
}

class _PressableState extends State<Pressable> with SingleTickerProviderStateMixin {
  late final _c = AnimationController.unbounded(vsync: this, value: 0);

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  void _press(bool down) => _c.springTo(down ? 1 : 0, down ? spring(120, 0) : pressSpring);

  @override
  Widget build(BuildContext context) {
    final still = MediaQuery.disableAnimationsOf(context);
    return Semantics(
      label: widget.label,
      button: true,
      selected: widget.selected,
      enabled: widget.onTap != null,
      excludeSemantics: widget.label != null && !widget.group,
      explicitChildNodes: widget.group,
      onTap: widget.onTap,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        excludeFromSemantics: true,
        onTapDown: widget.onTap == null ? null : (_) => _press(true),
        onTapUp: (_) => _press(false),
        onTapCancel: () => _press(false),
        onTap: widget.onTap == null
            ? null
            : () {
                if (widget.haptic) HapticFeedback.lightImpact();
                widget.onTap!();
              },
        child: AnimatedBuilder(
          animation: _c,
          builder: (_, child) => Opacity(
            opacity: (1 - 0.25 * _c.value).clamp(0.0, 1.0),
            child: Transform.scale(scale: still ? 1 : 1 - (1 - widget.scale) * _c.value, child: child),
          ),
          child: widget.child,
        ),
      ),
    );
  }
}

/// An icon with at least Apple's 44 points to touch.
class IconTap extends StatelessWidget {
  const IconTap(this.icon, {super.key, required this.label, required this.onTap, this.size = 24, this.color, this.haptic = false, this.selected});
  final IconData icon;
  final String label;
  final VoidCallback? onTap;
  final double size;
  final Color? color;
  final bool haptic;
  final bool? selected;

  @override
  Widget build(BuildContext context) => Pressable(
    label: label,
    onTap: onTap,
    scale: 0.86,
    haptic: haptic,
    selected: selected,
    child: ConstrainedBox(
      constraints: const BoxConstraints(minWidth: 44, minHeight: 44),
      child: Center(
        widthFactor: 1,
        heightFactor: 1,
        child: AnimatedSwitcher(
          duration: const Duration(milliseconds: 160),
          transitionBuilder: (c, a) => FadeTransition(
            opacity: a,
            child: ScaleTransition(scale: Tween(begin: 0.7, end: 1.0).animate(a), child: c),
          ),
          child: Icon(icon, key: ValueKey(icon), size: size, color: color ?? Look.of(context).text),
        ),
      ),
    ),
  );
}

/// The desktop's colors, light and dark (ui_kit.go).
class Look {
  const Look._(this.dark, this.bg, this.panel, this.text, this.muted, this.faint, this.hairline, this.press, this.accent);
  final bool dark;
  final Color bg, panel, text, muted, faint, hairline, press, accent;

  static const light = Look._(
    false,
    Color(0xFFFFFFFF),
    Color(0xFFF4F4F6),
    Color(0xFF283248),
    Color(0xFF515769),
    Color(0xFF7B808E),
    Color(0x12000000),
    Color(0x14000000),
    Color(0xFFDC2F3C),
  );
  static const night = Look._(
    true,
    Color(0xFF141416),
    Color(0xFF1C1C1F),
    Color(0xFFFFFFFF),
    Color(0xFFD1D1D3),
    Color(0xFFA3A3A3),
    Color(0x12FFFFFF),
    Color(0x1AFFFFFF),
    Color(0xFFF0525B),
  );

  static Look of(BuildContext context) => MediaQuery.platformBrightnessOf(context) == Brightness.dark ? night : light;
}

/// A sheet of choices as wide as a phone's, on a tablet too.
Widget sheetWidth(Widget sheet) => ConstrainedBox(constraints: const BoxConstraints(maxWidth: 480), child: sheet);
