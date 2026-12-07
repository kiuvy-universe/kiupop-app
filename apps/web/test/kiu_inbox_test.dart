import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:kiupop/core/network/api_client.dart';
import 'package:kiupop/features/agent/data/agent_models.dart';
import 'package:kiupop/features/agent/presentation/kiu_inbox.dart';
import 'package:kiupop/l10n/app_localizations.dart';

Widget app(Future<ApiResult<List<AgentNotification>>> Function() load) =>
    MaterialApp(
      locale: const Locale('en'),
      theme: ThemeData.dark(),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      home: Scaffold(body: KiuInbox(load: load)),
    );

void main() {
  testWidgets('404 is explicit and offers no invalid retry', (tester) async {
    await tester.pumpWidget(
      app(() async => const ApiFailure(ApiFailureKind.server, statusCode: 404)),
    );
    await tester.pumpAndSettle();
    expect(
      find.text('Notifications are unavailable in this session.'),
      findsOneWidget,
    );
    expect(find.byType(TextButton), findsNothing);
  });

  testWidgets('retry shows milestones in a narrow, dark screen', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    var attempts = 0;
    await tester.pumpWidget(
      app(() async {
        attempts++;
        if (attempts == 1) return const ApiFailure(ApiFailureKind.unreachable);
        return ApiSuccess([
          AgentNotification(
            AgentNotificationType.ready,
            DateTime.utc(2026, 11, 24),
          ),
        ]);
      }),
    );
    await tester.pumpAndSettle();
    expect(find.text('We couldn’t load the notifications.'), findsOneWidget);
    await tester.tap(find.byType(TextButton));
    await tester.pumpAndSettle();
    expect(find.text('Your store is ready to review.'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('empty notifications has its own state', (tester) async {
    await tester.pumpWidget(app(() async => const ApiSuccess([])));
    await tester.pumpAndSettle();
    expect(
      find.text('There are no notifications for this store yet.'),
      findsOneWidget,
    );
  });

  test('unknown kinds and malformed timestamps are ignored', () {
    expect(
      AgentNotification.fromJson({
        'type': 'external.unknown',
        'createdAt': '2026-11-24',
      }),
      isNull,
    );
    expect(
      AgentNotification.fromJson({
        'type': 'store.ready',
        'createdAt': 'invalid',
      }),
      isNull,
    );
  });
}
