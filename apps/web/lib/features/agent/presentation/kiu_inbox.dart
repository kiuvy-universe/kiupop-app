import 'package:flutter/material.dart';

import '../../../core/network/api_client.dart';
import '../../../core/theme/app_theme.dart';
import '../../../l10n/app_localizations.dart';
import '../data/agent_models.dart';

class KiuInbox extends StatefulWidget {
  const KiuInbox({super.key, required this.load});

  final Future<ApiResult<List<AgentNotification>>> Function() load;

  @override
  State<KiuInbox> createState() => _KiuInboxState();
}

class _KiuInboxState extends State<KiuInbox> {
  late Future<ApiResult<List<AgentNotification>>> _result = widget.load();

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return FutureBuilder<ApiResult<List<AgentNotification>>>(
      future: _result,
      builder: (context, snapshot) {
        final Widget content;
        if (snapshot.connectionState != ConnectionState.done) {
          content = CircularProgressIndicator(
            semanticsLabel: l10n.agentInboxTitle,
          );
        } else {
          content = switch (snapshot.data) {
            ApiSuccess(:final value) when value.isEmpty => Text(
              l10n.agentInboxEmpty,
            ),
            ApiSuccess(:final value) => Column(
              children: [
                for (final item in value)
                  ListTile(
                    title: Text(switch (item.type) {
                      AgentNotificationType.ready => l10n.agentInboxReady,
                      AgentNotificationType.published =>
                        l10n.agentInboxPublished,
                    }),
                    subtitle: Text(
                      MaterialLocalizations.of(context)
                          .formatMediumDate(item.createdAt.toLocal()),
                    ),
                  ),
              ],
            ),
            ApiFailure(statusCode: 404) => Text(l10n.agentInboxUnavailable),
            ApiFailure() || null => Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(l10n.agentInboxError),
                TextButton(
                  onPressed: () {
                    final result = widget.load();
                    setState(() {
                      _result = result;
                    });
                  },
                  child: Text(l10n.retry),
                ),
              ],
            ),
          };
        }
        return Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(KPopSpace.gutter),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Semantics(
                  header: true,
                  child: Text(
                    l10n.agentInboxTitle,
                    style: Theme.of(context).textTheme.titleLarge,
                  ),
                ),
                const SizedBox(height: KPopSpace.md),
                content,
              ],
            ),
          ),
        );
      },
    );
  }
}
