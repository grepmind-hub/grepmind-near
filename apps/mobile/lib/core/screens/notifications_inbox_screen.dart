import 'package:flutter/material.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/abashyaka_wave_header.dart';
import 'package:abashyaka_mobile/core/widgets/fluid_wave_painter.dart';

class NotificationsInboxScreen extends StatefulWidget {
  final String? businessId;
  final String title;
  final FluidWaveVariant variant;

  const NotificationsInboxScreen({
    super.key,
    this.businessId,
    this.title = 'Notifications',
    this.variant = FluidWaveVariant.merchant,
  });

  @override
  State<NotificationsInboxScreen> createState() =>
      _NotificationsInboxScreenState();
}

class _NotificationsInboxScreenState extends State<NotificationsInboxScreen> {
  bool _loading = true;
  String? _error;
  List<Map<String, dynamic>> _items = const [];

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.dio.get<Map<String, dynamic>>(
        '/notifications',
        queryParameters:
            widget.businessId != null && widget.businessId!.isNotEmpty
                ? {'business_id': widget.businessId}
                : null,
      );
      final raw = res.data?['data'] as List<dynamic>? ?? const [];
      if (!mounted) return;
      setState(() {
        _items = raw.whereType<Map<String, dynamic>>().toList(growable: false);
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = 'Unable to load notifications.';
        _loading = false;
      });
    }
  }

  Future<void> _markRead(String id) async {
    if (id.isEmpty) return;
    setState(() {
      _items = _items
          .map((item) => item['id']?.toString() == id
              ? {...item, 'is_read': true}
              : item)
          .toList(growable: false);
    });
    try {
      await apiClient.post('/notifications/$id/read');
    } catch (_) {}
  }

  Future<void> _markAllRead() async {
    final unreadIds = _items
        .where((i) => i['is_read'] != true)
        .map((i) => i['id']?.toString() ?? '')
        .where((id) => id.isNotEmpty)
        .toList();
    if (unreadIds.isEmpty) return;
    setState(() {
      _items = _items
          .map((item) => {...item, 'is_read': true})
          .toList(growable: false);
    });
    for (final id in unreadIds) {
      try {
        await apiClient.post('/notifications/$id/read');
      } catch (_) {}
    }
  }

  IconData _iconForType(String type) {
    final lower = type.toLowerCase();
    if (lower.contains('cancel')) return Icons.cancel_outlined;
    if (lower.contains('ready')) return Icons.inventory_2_outlined;
    if (lower.contains('offer') || lower.contains('dispatch')) {
      return Icons.local_shipping_outlined;
    }
    if (lower.contains('order')) return Icons.shopping_bag_outlined;
    if (lower.contains('cod') || lower.contains('settlement')) {
      return Icons.account_balance_wallet_outlined;
    }
    if (lower.contains('approved') || lower.contains('verify')) {
      return Icons.verified_outlined;
    }
    if (lower.contains('service') || lower.contains('appointment')) {
      return Icons.calendar_today_outlined;
    }
    return Icons.notifications_outlined;
  }

  Color _colorForType(String type) {
    final lower = type.toLowerCase();
    if (lower.contains('cancel') || lower.contains('reject')) {
      return AbashyakaColors.error;
    }
    if (lower.contains('ready') ||
        lower.contains('approved') ||
        lower.contains('verified')) {
      return AbashyakaColors.success;
    }
    if (lower.contains('cod') || lower.contains('settlement')) {
      return AbashyakaColors.signatureTeal;
    }
    if (lower.contains('offer') || lower.contains('order')) {
      return AbashyakaColors.saffronOrange;
    }
    return AbashyakaColors.signatureTeal;
  }

  String _formatTime(String? raw) {
    if (raw == null || raw.isEmpty) return '';
    final dt = DateTime.tryParse(raw)?.toLocal();
    if (dt == null) return '';
    final diff = DateTime.now().difference(dt);
    if (diff.inMinutes < 1) return 'Just now';
    if (diff.inMinutes < 60) return '${diff.inMinutes}m ago';
    if (diff.inHours < 24) return '${diff.inHours}h ago';
    if (diff.inDays < 7) return '${diff.inDays}d ago';
    return '${dt.day}/${dt.month}/${dt.year}';
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final unreadCount = _items.where((i) => i['is_read'] != true).length;

    return Scaffold(
      backgroundColor: palette.canvas,
      body: Column(
        children: [
          AbashyakaWaveHeader(
            title: widget.title,
            subtitle: unreadCount > 0
                ? '$unreadCount unread notification${unreadCount == 1 ? '' : 's'}'
                : 'All caught up',
            variant: widget.variant,
            showBackButton: true,
            actions: [
              if (unreadCount > 0)
                AbashyakaWaveActionButton(
                  icon: Icons.done_all_rounded,
                  tooltip: 'Mark all read',
                  onPressed: _markAllRead,
                ),
              AbashyakaWaveActionButton(
                icon: Icons.refresh_rounded,
                tooltip: 'Refresh',
                onPressed: _load,
              ),
            ],
          ),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : _error != null
                    ? Center(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text(
                              _error!,
                              style: TextStyle(color: palette.textSecondary),
                            ),
                            const SizedBox(height: 12),
                            ElevatedButton(
                              onPressed: _load,
                              child: const Text('Retry'),
                            ),
                          ],
                        ),
                      )
                    : _items.isEmpty
                        ? RefreshIndicator(
                            onRefresh: _load,
                            child: ListView(
                              children: [
                                SizedBox(
                                  height:
                                      MediaQuery.of(context).size.height * 0.45,
                                  child: Column(
                                    mainAxisAlignment: MainAxisAlignment.center,
                                    children: [
                                      Icon(
                                        Icons.notifications_none_rounded,
                                        size: 56,
                                        color: palette.textSecondary
                                            .withValues(alpha: 0.45),
                                      ),
                                      const SizedBox(height: 12),
                                      Text(
                                        'No notifications yet',
                                        style: TextStyle(
                                          fontSize: 16,
                                          fontWeight: FontWeight.w700,
                                          color: palette.textPrimary,
                                        ),
                                      ),
                                      const SizedBox(height: 4),
                                      Text(
                                        'Order alerts, pickups, and updates appear here.',
                                        style: TextStyle(
                                          fontSize: 13,
                                          color: palette.textSecondary,
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                            ),
                          )
                        : RefreshIndicator(
                            onRefresh: _load,
                            child: ListView.separated(
                              padding: const EdgeInsets.fromLTRB(16, 12, 16, 32),
                              itemCount: _items.length,
                              separatorBuilder: (_, __) =>
                                  const SizedBox(height: 10),
                              itemBuilder: (context, index) {
                                final item = _items[index];
                                final id = item['id']?.toString() ?? '';
                                final isRead = item['is_read'] == true;
                                final type = item['type']?.toString() ??
                                    item['event_type']?.toString() ??
                                    '';
                                final title = item['title']?.toString() ??
                                    'Abashyaka Update';
                                final body = item['body']?.toString() ?? '';
                                final time = _formatTime(
                                  item['created_at']?.toString(),
                                );
                                final accent = _colorForType(type);

                                return InkWell(
                                  borderRadius: BorderRadius.circular(16),
                                  onTap: () {
                                    if (!isRead) _markRead(id);
                                  },
                                  child: Container(
                                    padding: const EdgeInsets.all(14),
                                    decoration: BoxDecoration(
                                      color: isRead
                                          ? palette.card
                                          : accent.withValues(alpha: 0.06),
                                      borderRadius: BorderRadius.circular(16),
                                      border: Border.all(
                                        color: isRead
                                            ? palette.border
                                            : accent.withValues(alpha: 0.35),
                                      ),
                                    ),
                                    child: Row(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        Container(
                                          width: 40,
                                          height: 40,
                                          decoration: BoxDecoration(
                                            color: accent.withValues(
                                              alpha: 0.14,
                                            ),
                                            borderRadius:
                                                BorderRadius.circular(12),
                                          ),
                                          child: Icon(
                                            _iconForType(type),
                                            color: accent,
                                            size: 20,
                                          ),
                                        ),
                                        const SizedBox(width: 12),
                                        Expanded(
                                          child: Column(
                                            crossAxisAlignment:
                                                CrossAxisAlignment.start,
                                            children: [
                                              Row(
                                                children: [
                                                  Expanded(
                                                    child: Text(
                                                      title,
                                                      style: TextStyle(
                                                        fontSize: 14,
                                                        fontWeight: isRead
                                                            ? FontWeight.w600
                                                            : FontWeight.w800,
                                                        color:
                                                            palette.textPrimary,
                                                      ),
                                                    ),
                                                  ),
                                                  if (!isRead)
                                                    Container(
                                                      width: 8,
                                                      height: 8,
                                                      margin:
                                                          const EdgeInsets.only(
                                                        left: 6,
                                                      ),
                                                      decoration: BoxDecoration(
                                                        color: accent,
                                                        shape: BoxShape.circle,
                                                      ),
                                                    ),
                                                ],
                                              ),
                                              if (body.isNotEmpty) ...[
                                                const SizedBox(height: 4),
                                                Text(
                                                  body,
                                                  style: TextStyle(
                                                    fontSize: 13,
                                                    color:
                                                        palette.textSecondary,
                                                  ),
                                                ),
                                              ],
                                              if (time.isNotEmpty) ...[
                                                const SizedBox(height: 6),
                                                Text(
                                                  time,
                                                  style: TextStyle(
                                                    fontSize: 11,
                                                    color: palette.textSecondary
                                                        .withValues(
                                                      alpha: 0.75,
                                                    ),
                                                  ),
                                                ),
                                              ],
                                            ],
                                          ),
                                        ),
                                      ],
                                    ),
                                  ),
                                );
                              },
                            ),
                          ),
          ),
        ],
      ),
    );
  }
}
