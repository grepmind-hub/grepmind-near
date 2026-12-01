import 'package:flutter/material.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

/// Shared single-surface search field for customer discovery screens.
class DiscoverySearchField extends StatelessWidget {
  const DiscoverySearchField({
    super.key,
    required this.controller,
    required this.hint,
    this.onChanged,
    this.onSubmitted,
  });

  final TextEditingController controller;
  final String hint;
  final ValueChanged<String>? onChanged;
  final ValueChanged<String>? onSubmitted;

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final radius = BorderRadius.circular(24);
    return TextField(
      controller: controller,
      onChanged: onChanged,
      onSubmitted: onSubmitted,
      textInputAction: TextInputAction.search,
      style: Theme.of(context).textTheme.bodyMedium
          ?.copyWith(color: palette.textPrimary),
      decoration: InputDecoration(
        hintText: hint,
        hintStyle: TextStyle(color: palette.textMuted),
        prefixIcon: Icon(Icons.search_rounded, color: palette.accent),
        suffixIcon: onSubmitted == null
            ? null
            : IconButton(
                tooltip: 'Search',
                onPressed: () => onSubmitted!(controller.text),
                icon: Icon(Icons.arrow_forward_rounded, color: palette.accent),
              ),
        filled: true,
        fillColor: palette.card,
        isDense: true,
        contentPadding: const EdgeInsets.symmetric(vertical: 12),
        border: OutlineInputBorder(borderRadius: radius),
        enabledBorder: OutlineInputBorder(
          borderRadius: radius,
          borderSide: BorderSide(color: palette.border),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: radius,
          borderSide: BorderSide(color: palette.accent, width: 1.5),
        ),
      ),
    );
  }
}

class DiscoveryLocationButton extends StatelessWidget {
  const DiscoveryLocationButton({
    super.key,
    required this.label,
    required this.onPressed,
    this.foregroundColor,
  });

  final String label;
  final VoidCallback onPressed;
  final Color? foregroundColor;

  @override
  Widget build(BuildContext context) {
    final color = foregroundColor ?? context.abashyaka.textPrimary;
    return TextButton.icon(
      key: const ValueKey('discovery_location_button'),
      onPressed: onPressed,
      style: TextButton.styleFrom(
        foregroundColor: color,
        minimumSize: const Size(0, 48),
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
      ),
      icon: const Icon(Icons.location_on_outlined, size: 19),
      label: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(
            child: Text(label, maxLines: 1, overflow: TextOverflow.ellipsis),
          ),
          const SizedBox(width: 4),
          const Icon(Icons.keyboard_arrow_down_rounded, size: 18),
        ],
      ),
    );
  }
}
