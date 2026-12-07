import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:kiupop/features/agent/presentation/kiu_builder_page.dart';
import 'package:kiupop/features/stores/data/store_models.dart';

import 'helpers.dart';

/// KPOP-MULTI-001: «Mis tiendas», several stores per account, one primary.
const _draftSession = '8b2d3c4e-5f6a-4b7c-9d8e-0f1a2b3c4d5e';

FakeApi _apiWithStores() {
  final api = FakeApi();
  api.myStores = [
    {
      'slug': 'floreria-bella-2',
      'name': 'Florería Bella',
      'status': 'published',
      'primary': true,
      'plan_active': true,
      'session_id': '7a1c2b3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d',
    },
    {
      'slug': 'tienda-3f9a1c2e',
      'name': 'Dulce Luna',
      'status': 'draft',
      'primary': false,
      'plan_active': false,
      'session_id': _draftSession,
    },
  ];
  return api;
}

/// Reduced motion keeps pumpAndSettle deterministic.
void reduceMotion(WidgetTester tester) {
  tester.platformDispatcher.accessibilityFeaturesTestValue =
      const FakeAccessibilityFeatures(disableAnimations: true);
  addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
}

Future<FakePlatform> _open(
  WidgetTester tester,
  FakeApi api, {
  String at = '/mis-tiendas',
}) async {
  reduceMotion(tester);
  final platform = FakePlatform();
  await pumpApp(
    tester,
    servicesFor(api, platform, auth: FakeAuth(signedIn: true)),
    at: at,
    size: const Size(360, 780),
  );
  return platform;
}

Iterable<Map<String, dynamic>> _posts(FakeApi api, String path) => api.requests
    .where((r) => r.method == 'POST' && r.url.path == path)
    .map(
      (r) => r.body.isEmpty ? {} : jsonDecode(r.body) as Map<String, dynamic>,
    );

void main() {
  test('GET /me stores parse from the shared contract example', () {
    final stores = decodeOwnedStores(contractExample('me.json'));
    expect(stores.map((s) => s.slug), ['floreria-bella-2', 'tienda-3f9a1c2e']);
    expect(stores.first.primary && stores.first.planActive, isTrue);
    expect(stores.first.archivable, isFalse);
    expect(stores.last.published, isFalse);
    expect(stores.last.archivable, isTrue);
    expect(stores.last.sessionId, isNotNull);
  });

  testWidgets('lists primary, published and draft stores at 360 px', (
    tester,
  ) async {
    await _open(tester, _apiWithStores());
    expect(find.text('Mis tiendas'), findsOneWidget);
    expect(find.text('Florería Bella'), findsOneWidget);
    expect(find.text('Dulce Luna'), findsOneWidget);
    expect(find.text('Publicada'), findsOneWidget);
    expect(find.text('Borrador'), findsOneWidget);
    expect(find.text('Principal'), findsOneWidget);
    expect(find.text('Plan activo'), findsOneWidget);
    expect(
      find.descendant(
        of: find.byKey(const Key('store-floreria-bella-2')),
        matching: find.byKey(const Key('primary-badge')),
      ),
      findsOneWidget,
      reason: 'the badge is on the primary store',
    );

    // Published + primary: manage only.
    expect(find.byKey(const Key('store-manage-floreria-bella-2')), findsOne);
    expect(
      find.byKey(const Key('store-primary-floreria-bella-2')),
      findsNothing,
    );
    expect(
      find.byKey(const Key('store-archive-floreria-bella-2')),
      findsNothing,
    );
    expect(
      find.byKey(const Key('store-continue-floreria-bella-2')),
      findsNothing,
    );
    // Draft: keep building, make primary, archive.
    expect(find.byKey(const Key('store-continue-tienda-3f9a1c2e')), findsOne);
    expect(find.byKey(const Key('store-primary-tienda-3f9a1c2e')), findsOne);
    expect(find.byKey(const Key('store-archive-tienda-3f9a1c2e')), findsOne);
    expect(find.byKey(const Key('store-manage-tienda-3f9a1c2e')), findsNothing);
    expect(find.text('Crear otra tienda'), findsOneWidget);
  });

  testWidgets('empty state creates the first store with Kiu', (tester) async {
    final api = FakeApi();
    await _open(tester, api);
    expect(find.text('Todavía no tenés una tienda'), findsOneWidget);
    await tapVisible(tester, find.text('Crear mi tienda'));
    expect(_posts(api, '/api/v1/agent/sessions').single, {'new': true});
    expect(find.textContaining('Soy Kiu'), findsOneWidget);
    expect(
      api.requests.last.url.path,
      isNot('/api/v1/agent/sessions'),
      reason: 'the builder then follows the new session',
    );
    expect(
      api.requests.any(
        (r) =>
            r.method == 'GET' &&
            r.url.path == '/api/v1/agent/sessions/${api.kiu.sessionId}',
      ),
      isTrue,
    );
  });

  testWidgets('a failed load shows the reason and retries', (tester) async {
    final api = _apiWithStores()..meFailures = 1;
    await _open(tester, api);
    expect(find.text('No pudimos cargar tus tiendas'), findsOneWidget);
    expect(find.text('No pudimos leer tus tiendas.'), findsOneWidget);
    await tapVisible(tester, find.text('Reintentar'));
    expect(find.text('Florería Bella'), findsOneWidget);
  });

  testWidgets('at the store limit the server message is shown', (tester) async {
    final api = _apiWithStores()..storeLimit = true;
    await _open(tester, api);
    await tapVisible(tester, find.byKey(const Key('create-store')));
    expect(find.byKey(const Key('my-stores-problem')), findsOneWidget);
    expect(find.textContaining('Ya tenés 5 tiendas'), findsOneWidget);
    expect(
      find.byKey(const Key('problem-retry')),
      findsNothing,
      reason: 'retrying cannot help at the limit',
    );
    expect(find.text('Mis tiendas'), findsOneWidget, reason: 'stays here');
  });

  testWidgets('archiving a draft asks first and refreshes the list', (
    tester,
  ) async {
    final api = _apiWithStores();
    await _open(tester, api);
    const archive = Key('store-archive-tienda-3f9a1c2e');

    await tapVisible(tester, find.byKey(archive));
    expect(find.text('¿Archivar este borrador?'), findsOneWidget);
    expect(find.textContaining('No se borra nada'), findsOneWidget);
    await tester.tap(find.byKey(const Key('archive-cancel')));
    await tester.pumpAndSettle();
    expect(_posts(api, '/api/v1/me/stores/tienda-3f9a1c2e/archive'), isEmpty);
    expect(find.text('Dulce Luna'), findsOneWidget);

    await tapVisible(tester, find.byKey(archive));
    await tester.tap(find.byKey(const Key('archive-confirm')));
    await tester.pumpAndSettle();
    expect(
      _posts(api, '/api/v1/me/stores/tienda-3f9a1c2e/archive'),
      hasLength(1),
    );
    expect(find.byKey(const Key('store-tienda-3f9a1c2e')), findsNothing);
    expect(find.text('Archivamos «Dulce Luna».'), findsOneWidget);
  });

  testWidgets('make primary: a failure is visible and retries', (tester) async {
    final api = _apiWithStores()..storeActionFailures = 1;
    await _open(tester, api);
    await tapVisible(
      tester,
      find.byKey(const Key('store-primary-tienda-3f9a1c2e')),
    );
    expect(find.text('Se cortó la conexión.'), findsOneWidget);
    await tapVisible(tester, find.byKey(const Key('problem-retry')));
    expect(
      _posts(api, '/api/v1/me/stores/tienda-3f9a1c2e/primary'),
      hasLength(2),
    );
    expect(find.byKey(const Key('my-stores-problem')), findsNothing);
    expect(
      find.descendant(
        of: find.byKey(const Key('store-tienda-3f9a1c2e')),
        matching: find.byKey(const Key('primary-badge')),
      ),
      findsOneWidget,
    );
    expect(find.byKey(const Key('store-primary-floreria-bella-2')), findsOne);
  });

  testWidgets('«Seguir con Kiu» opens that store\'s conversation', (
    tester,
  ) async {
    final api = _apiWithStores();
    api.kiu
      ..sessionId = _draftSession
      ..exists = true;
    await _open(tester, api);
    await tapVisible(
      tester,
      find.byKey(const Key('store-continue-tienda-3f9a1c2e')),
    );
    expect(
      api.requests.where(
        (r) => r.url.path == '/api/v1/agent/sessions/$_draftSession',
      ),
      isNotEmpty,
    );
    expect(
      api.requests.where((r) => r.url.path == '/api/v1/agent/sessions/current'),
      isEmpty,
      reason: 'it opens the chosen store, not the latest one',
    );
    await chooseWriting(tester);
    expect(find.byKey(const Key('kiu-input')), findsOneWidget);
  });

  testWidgets('«Administrar» sends X-KiuPop-Store; sign-out forgets it', (
    tester,
  ) async {
    final api = _apiWithStores();
    api.myStores.add({
      'slug': 'mercado-sol',
      'name': 'Mercado Sol',
      'status': 'published',
      'primary': false,
      'plan_active': true,
    });
    reduceMotion(tester);
    final services = servicesFor(
      api,
      FakePlatform(),
      auth: FakeAuth(signedIn: true),
    );
    await pumpApp(
      tester,
      services,
      at: '/mis-tiendas',
      size: const Size(360, 780),
    );
    expect(services.selectedStore, isNull);

    await tapVisible(tester, find.byKey(const Key('store-manage-mercado-sol')));
    expect(find.text('Mercado Sol'), findsOneWidget, reason: 'admin header');
    expect(services.selectedStore, 'mercado-sol');
    final admin = api.requests.where(
      (r) => r.url.path.startsWith('/api/v1/admin/'),
    );
    expect(admin, isNotEmpty);
    expect(admin.map((r) => r.headers['X-KiuPop-Store']).toSet(), {
      'mercado-sol',
    }, reason: 'every admin request is for the chosen store');
    expect(
      api.requests
          .where((r) => !r.url.path.startsWith('/api/v1/admin/'))
          .where((r) => r.headers.containsKey('X-KiuPop-Store')),
      isEmpty,
      reason: 'only admin endpoints carry the store',
    );

    // From the admin, «Mis tiendas» is one tap away in the settings.
    await tapVisible(tester, find.byKey(const Key('open-settings')));
    expect(find.byKey(const Key('open-my-stores')), findsOneWidget);
    await tapVisible(tester, find.byKey(const Key('sign-out')));
    expect(services.selectedStore, isNull);
  });

  testWidgets('without a chosen store the admin uses the primary', (
    tester,
  ) async {
    final api = _apiWithStores();
    final services = servicesFor(
      api,
      FakePlatform(),
      auth: FakeAuth(signedIn: true),
    );
    services.selectStore('tienda-3f9a1c2e'); // a stale pick
    reduceMotion(tester);
    await pumpApp(tester, services, at: '/mi-tienda');
    expect(services.selectedStore, isNull);
    expect(api.lastStoreHeader, isNull);
    expect(find.text('Flores de Occidente'), findsOneWidget);
  });

  testWidgets('a picked store missing from the account goes back to the list', (
    tester,
  ) async {
    final api = _apiWithStores();
    await _open(tester, api, at: '/mi-tienda?tienda=ajena');
    expect(find.text('No encontramos esa tienda en tu cuenta'), findsOneWidget);
    await tapVisible(tester, find.text('Mis tiendas'));
    expect(find.text('Florería Bella'), findsOneWidget);
  });

  testWidgets('signed-out visitors are sent to login', (tester) async {
    reduceMotion(tester);
    await pumpApp(
      tester,
      servicesFor(FakeApi(), FakePlatform()),
      at: '/mis-tiendas',
    );
    expect(find.text('Creá tu tienda con Kiu'), findsOneWidget);
  });

  group('Kiu builder', () {
    void published(FakeApi api) {
      api.kiu
        ..exists = true
        ..status = 'published'
        ..published = true
        ..turn = 3;
    }

    testWidgets('«Crear otra tienda» opens a new store even with a draft', (
      tester,
    ) async {
      final api = _apiWithStores();
      published(api);
      await _open(tester, api, at: '/kiu');
      final before = api.kiu.sessionId;
      await tapVisible(tester, find.byKey(const Key('new-store')));
      expect(_posts(api, '/api/v1/agent/sessions').last, {'new': true});
      expect(api.kiu.sessionId, isNot(before));
      expect(find.textContaining('Soy Kiu'), findsOneWidget);
      expect(find.byKey(const Key('new-store')), findsNothing);
      final router = GoRouter.of(tester.element(find.byType(KiuBuilderPage)));
      expect(
        router
            .routerDelegate
            .currentConfiguration
            .uri
            .queryParameters['sesion'],
        api.kiu.sessionId,
        reason: 'a reload resumes the new store',
      );
    });

    testWidgets('at the limit the share card stays and says why', (
      tester,
    ) async {
      final api = _apiWithStores()..storeLimit = true;
      published(api);
      await _open(tester, api, at: '/kiu');
      await tapVisible(tester, find.byKey(const Key('new-store')));
      expect(find.textContaining('Ya tenés 5 tiendas'), findsOneWidget);
      expect(find.byKey(const Key('new-store')), findsOneWidget);
    });

    testWidgets('/kiu?nueva=1 opens one new store, then pins it in the URL', (
      tester,
    ) async {
      final api = _apiWithStores();
      api.kiu.exists = true;
      await _open(tester, api, at: '/kiu?nueva=1');
      expect(_posts(api, '/api/v1/agent/sessions').toList(), [
        {'new': true},
      ]);
      final router = GoRouter.of(tester.element(find.byType(KiuBuilderPage)));
      final uri = router.routerDelegate.currentConfiguration.uri;
      expect(uri.queryParameters, {'sesion': api.kiu.sessionId});
      expect(api.kiu.newSessions, 1, reason: 'pinning does not reopen');
    });

    testWidgets('at the limit /kiu?nueva=1 points to «Mis tiendas»', (
      tester,
    ) async {
      final api = _apiWithStores()..storeLimit = true;
      await _open(tester, api, at: '/kiu?nueva=1');
      expect(find.text('Llegaste al máximo de tiendas'), findsOneWidget);
      await tapVisible(tester, find.text('Mis tiendas'));
      expect(find.text('Florería Bella'), findsOneWidget);
    });

    testWidgets('settings lead to «Mis tiendas»', (tester) async {
      final api = _apiWithStores();
      await _open(tester, api, at: '/kiu');
      await tapVisible(tester, find.byKey(const Key('open-settings')));
      await tapVisible(tester, find.byKey(const Key('open-my-stores')));
      expect(find.text('Dulce Luna'), findsOneWidget);
    });
  });
}
