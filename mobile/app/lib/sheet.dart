import 'dart:async';
import 'dart:math' as math;

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter/physics.dart';

import 'motion.dart';

/// Holds the sheets, over the tabs and the playing page. What a sheet starts
/// outlives it, and asks for the next one here.
final root = GlobalKey<NavigatorState>();

/// Opens a page in the tab shown, putting the playing page away.
void Function(Widget page) goTo = (_) {};

/// Shows [builder]'s panel from the bottom. It is opaque, where the system's
/// blurs what is behind it: over the lyrics that took longer than a frame.
///
/// A [form] holds more than a few lines: on a tablet it is a card amid the
/// screen, as an iPad's settings are.
Future<T?> showSheet<T>(BuildContext context, WidgetBuilder builder, {double width = 480, bool form = false}) => Navigator.of(context, rootNavigator: true).push(_SheetRoute<T>(builder, width, form));

class _SheetRoute<T> extends PopupRoute<T> {
  _SheetRoute(this.builder, this.width, this.form);
  final WidgetBuilder builder;
  final double width;
  final bool form;

  @override
  Color get barrierColor => const Color(0x73000000);
  @override
  bool get barrierDismissible => true;
  @override
  String get barrierLabel => '关闭';
  @override
  Duration get transitionDuration => const Duration(milliseconds: 400);

  @override
  Simulation createSimulation({required bool forward}) => SpringSimulation(spring(forward ? 400 : 320, 0), controller!.value, forward ? 1 : 0, controller!.velocity, snapToEnd: true);

  @override
  Widget buildPage(BuildContext context, Animation<double> a, Animation<double> b) {
    final size = MediaQuery.sizeOf(context);
    final card = form && size.width >= 600 && size.height >= 500;
    return Align(
      alignment: card ? Alignment.center : Alignment.bottomCenter,
      child: AnimatedPadding(
        duration: const Duration(milliseconds: 200),
        curve: Curves.easeOutCubic,
        padding: EdgeInsets.only(top: MediaQuery.paddingOf(context).top + 24, bottom: MediaQuery.viewInsetsOf(context).bottom + (card ? 40 : 0)),
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: width, maxHeight: card ? 820 : double.infinity),
          child: SlideTransition(
            position: a.drive(Tween(begin: Offset(0, card ? 1.3 : 1), end: Offset.zero)),
            child: RepaintBoundary(
              child: _Panel(
                route: this,
                card: card,
                child: Builder(builder: builder),
              ),
            ),
          ),
        ),
      ),
    );
  }

  void _drag(double part) => controller!.value -= part;

  void _drop(double velocity) {
    if (!isCurrent) return;
    if (velocity > 0.9 || velocity > -0.9 && controller!.value < 0.6) return navigator!.pop();
    controller!.animateWith(SpringSimulation(spring(320, 0), controller!.value, 1, -velocity, snapToEnd: true));
  }
}

class _Panel extends StatelessWidget {
  const _Panel({required this.route, required this.card, required this.child});
  final _SheetRoute route;
  final bool card;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    double part(double d) => d / math.max(1, context.size!.height);
    return Semantics(
      scopesRoute: true,
      explicitChildNodes: true,
      child: GestureDetector(
        onVerticalDragUpdate: (d) => route._drag(part(d.delta.dy)),
        onVerticalDragEnd: (d) => route._drop(part(d.primaryVelocity ?? 0)),
        child: Container(
          width: double.infinity,
          clipBehavior: Clip.antiAlias,
          decoration: ShapeDecoration(
            color: look.panel,
            shape: card ? corners(radiusPanel) : const RoundedSuperellipseBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(radiusPanel))),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                margin: const EdgeInsets.only(top: 8, bottom: 6),
                width: 36,
                height: 5,
                decoration: ShapeDecoration(color: look.hairline.withValues(alpha: 0.22), shape: corners(2.5)),
              ),
              Flexible(child: child),
            ],
          ),
        ),
      ),
    );
  }
}

class SheetTitle extends StatelessWidget {
  const SheetTitle(this.text, {super.key, this.note});
  final String text;
  final String? note;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 8, 8, 8),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  text,
                  style: TextStyle(color: look.text, fontSize: 20, fontWeight: FontWeight.w700),
                ),
                if (note != null)
                  Padding(
                    padding: const EdgeInsets.only(top: 4),
                    child: Text(note!, style: TextStyle(color: look.faint, fontSize: 13, height: 1.4)),
                  ),
              ],
            ),
          ),
          IconTap(CupertinoIcons.xmark, label: '关闭', size: 18, color: look.muted, onTap: () => Navigator.pop(context)),
        ],
      ),
    );
  }
}

/// A line to tap in a sheet or in the settings.
class Line extends StatelessWidget {
  const Line(this.text, {super.key, this.icon, this.leading, this.sub, this.value, this.trailing, this.onTap, this.on, this.danger = false});
  final String text;
  final IconData? icon;
  final Widget? leading, trailing;
  final String? sub, value;
  final VoidCallback? onTap;

  /// Set for one of several choices: whether it is the one chosen.
  final bool? on;
  final bool danger;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    final ink = danger || on == true ? look.accent : look.text;
    final row = ConstrainedBox(
      constraints: const BoxConstraints(minHeight: 52),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 8),
        child: Row(
          children: [
            if (icon != null) ...[Icon(icon, size: 21, color: danger ? look.accent : look.muted), const SizedBox(width: 14)],
            if (leading != null) ...[leading!, const SizedBox(width: 12)],
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    text,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(color: ink, fontSize: 16, fontWeight: on == true ? FontWeight.w600 : FontWeight.w400),
                  ),
                  if (sub != null) Text(sub!, style: TextStyle(color: look.faint, fontSize: 13, height: 1.4)),
                ],
              ),
            ),
            if (value != null)
              Padding(
                padding: const EdgeInsets.only(left: 12),
                child: Text(value!, style: TextStyle(color: look.faint, fontSize: 15)),
              ),
            if (on == true) Icon(CupertinoIcons.checkmark, size: 18, color: look.accent),
            ?trailing,
          ],
        ),
      ),
    );
    if (onTap == null) return row;
    return Pressable(label: [text, ?value].join('，'), selected: on, scale: 0.98, onTap: onTap, child: row);
  }
}

/// Asks which of [choices], each a value and its name.
Future<T?> choose<T>(BuildContext context, String title, Map<T, String> choices, T? now, {String? note}) => showSheet<T>(
  context,
  (context) => SingleChildScrollView(
    padding: EdgeInsets.only(bottom: MediaQuery.paddingOf(context).bottom + 12),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        SheetTitle(title, note: note),
        for (final c in choices.entries) Line(c.value, on: c.key == now, onTap: () => Navigator.pop(context, c.key)),
      ],
    ),
  ),
);

/// Asks for a name. Null where nothing was given.
Future<String?> askName(BuildContext context, String title, {String was = ''}) => showSheet<String>(context, (_) => _Name(title, was));

class _Name extends StatefulWidget {
  const _Name(this.title, this.was);
  final String title, was;
  @override
  State<_Name> createState() => _NameState();
}

class _NameState extends State<_Name> {
  late final _text = TextEditingController(text: widget.was);

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  void _done() {
    final name = _text.text.trim();
    if (name.isNotEmpty) Navigator.pop(context, name == widget.was ? null : name);
  }

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    return SingleChildScrollView(
      padding: EdgeInsets.only(bottom: MediaQuery.paddingOf(context).bottom + 20),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SheetTitle(widget.title),
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 4, 20, 16),
            child: CupertinoTextField(
              controller: _text,
              autofocus: true,
              maxLength: 40,
              placeholder: '歌单名称',
              padding: const EdgeInsets.all(14),
              style: TextStyle(color: look.text, fontSize: 17),
              decoration: BoxDecoration(color: look.press, borderRadius: BorderRadius.circular(radiusCover)),
              onSubmitted: (_) => _done(),
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 20),
            child: PillButton('完成', onTap: _done),
          ),
        ],
      ),
    );
  }
}

/// Asks before something that cannot be undone.
Future<bool> sure(BuildContext context, String title, String note, String act) async =>
    await showSheet<bool>(
      context,
      (context) => SingleChildScrollView(
        padding: EdgeInsets.fromLTRB(0, 0, 0, MediaQuery.paddingOf(context).bottom + 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SheetTitle(title, note: note),
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 8, 20, 0),
              child: PillButton(act, onTap: () => Navigator.pop(context, true)),
            ),
          ],
        ),
      ),
    ) ??
    false;

OverlayEntry? _said;
Timer? _hush;

/// Says what came of a tap, for a moment, over everything.
void say(String text) {
  final over = root.currentState?.overlay;
  if (over == null) return;
  _hush?.cancel();
  _said?.remove();
  final entry = OverlayEntry(
    builder: (context) => Positioned(
      left: 24,
      right: 24,
      top: MediaQuery.paddingOf(context).top + 10,
      child: IgnorePointer(
        child: Center(
          child: TweenAnimationBuilder<double>(
            tween: Tween(begin: 0, end: 1),
            duration: const Duration(milliseconds: 280),
            curve: Curves.easeOutCubic,
            builder: (_, a, child) => Opacity(
              opacity: a,
              child: Transform.translate(offset: Offset(0, -12 * (1 - a)), child: child),
            ),
            child: Semantics(
              liveRegion: true,
              child: Container(
                padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 11),
                decoration: ShapeDecoration(color: const Color(0xF22C2C30), shape: corners(radiusCard)),
                child: DefaultTextStyle(
                  style: const TextStyle(color: Color(0xFFFFFFFF), fontSize: 15),
                  child: Text(text, textAlign: TextAlign.center),
                ),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  _said = entry;
  over.insert(entry);
  _hush = Timer(const Duration(milliseconds: 1900), () {
    entry.remove();
    if (_said == entry) _said = null;
  });
}

class PillButton extends StatelessWidget {
  const PillButton(this.text, {super.key, required this.onTap, this.icon, this.quiet = false, this.small = false});
  final String text;
  final IconData? icon;
  final VoidCallback? onTap;
  final bool quiet, small;

  @override
  Widget build(BuildContext context) {
    final look = Look.of(context);
    final ink = quiet ? look.accent : const Color(0xFFFFFFFF);
    return Pressable(
      label: text,
      onTap: onTap,
      haptic: true,
      child: Container(
        height: small ? 36 : 46,
        padding: EdgeInsets.symmetric(horizontal: small ? 16 : 22),
        decoration: ShapeDecoration(color: quiet ? look.press : look.accent, shape: corners(small ? 11 : 14)),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            if (icon != null) ...[Icon(icon, size: small ? 15 : 18, color: ink), const SizedBox(width: 8)],
            Flexible(
              child: Text(
                text,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: ink, fontSize: small ? 14 : 16, fontWeight: FontWeight.w600),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
