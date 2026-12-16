import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';

/// Uber/Zomato-style slide-to-confirm control for critical rider delivery actions.
/// Prevents accidental taps while riding and provides tactile haptic confirmation.
class AbashyakaSwipeConfirm extends StatefulWidget {
  final String label;
  final IconData icon;
  final Color color;
  final bool busy;
  final VoidCallback? onConfirmed;

  const AbashyakaSwipeConfirm({
    super.key,
    required this.label,
    required this.onConfirmed,
    this.icon = Icons.arrow_forward_rounded,
    this.color = AbashyakaColors.signatureTeal,
    this.busy = false,
  });

  @override
  State<AbashyakaSwipeConfirm> createState() => _AbashyakaSwipeConfirmState();
}

class _AbashyakaSwipeConfirmState extends State<AbashyakaSwipeConfirm> {
  double _dragX = 0;
  bool _triggered = false;

  @override
  void didUpdateWidget(covariant AbashyakaSwipeConfirm oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!widget.busy && oldWidget.busy) {
      _dragX = 0;
      _triggered = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final disabled = widget.busy || widget.onConfirmed == null;

    return Semantics(
      button: true,
      label: widget.label,
      child: LayoutBuilder(
        builder: (context, constraints) {
          const height = 54.0;
          const thumbSize = 46.0;
          const padding = 4.0;
          final maxDrag = (constraints.maxWidth - thumbSize - padding * 2)
              .clamp(0.0, double.infinity);
          final progress = maxDrag > 0 ? (_dragX / maxDrag).clamp(0.0, 1.0) : 0.0;

          return Container(
            height: height,
            decoration: BoxDecoration(
              color: widget.color.withValues(alpha: disabled ? 0.45 : 0.14),
              borderRadius: BorderRadius.circular(16),
              border: Border.all(
                color: widget.color.withValues(alpha: disabled ? 0.35 : 0.55),
                width: 1.3,
              ),
            ),
            child: Stack(
              alignment: Alignment.center,
              children: [
                // Fill progress trail
                Positioned(
                  left: 0,
                  top: 0,
                  bottom: 0,
                  width: (_dragX + thumbSize + padding * 2)
                      .clamp(0.0, constraints.maxWidth),
                  child: Container(
                    decoration: BoxDecoration(
                      color: widget.color.withValues(alpha: 0.22),
                      borderRadius: BorderRadius.circular(15),
                    ),
                  ),
                ),
                // Center instruction label
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 56),
                  child: AnimatedOpacity(
                    opacity: (1.0 - progress * 1.1).clamp(0.15, 1.0),
                    duration: const Duration(milliseconds: 60),
                    child: Text(
                      widget.busy ? 'Updating...' : 'Swipe · ${widget.label}',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w800,
                        color: context.abashyaka.isDark
                            ? Colors.white
                            : widget.color,
                      ),
                    ),
                  ),
                ),
                // Draggable thumb
                Positioned(
                  left: padding + _dragX,
                  child: GestureDetector(
                    onHorizontalDragUpdate: disabled
                        ? null
                        : (details) {
                            if (_triggered) return;
                            setState(() {
                              _dragX = (_dragX + details.delta.dx)
                                  .clamp(0.0, maxDrag);
                            });
                          },
                    onHorizontalDragEnd: disabled
                        ? null
                        : (_) {
                            if (_triggered) return;
                            if (maxDrag > 0 && _dragX >= maxDrag * 0.78) {
                              setState(() {
                                _dragX = maxDrag;
                                _triggered = true;
                              });
                              HapticFeedback.heavyImpact();
                              widget.onConfirmed?.call();
                            } else {
                              setState(() => _dragX = 0);
                            }
                          },
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 120),
                      width: thumbSize,
                      height: thumbSize,
                      decoration: BoxDecoration(
                        color: widget.color,
                        borderRadius: BorderRadius.circular(13),
                        boxShadow: [
                          BoxShadow(
                            color: widget.color.withValues(alpha: 0.35),
                            blurRadius: 8,
                            offset: const Offset(0, 2),
                          ),
                        ],
                      ),
                      child: widget.busy
                          ? const Center(
                              child: SizedBox(
                                width: 20,
                                height: 20,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2.2,
                                  color: Colors.white,
                                ),
                              ),
                            )
                          : Icon(widget.icon, color: Colors.white, size: 22),
                    ),
                  ),
                ),
              ],
            ),
          );
        },
      ),
    );
  }
}
