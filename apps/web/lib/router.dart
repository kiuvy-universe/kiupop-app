import 'package:flutter/foundation.dart';
import 'package:go_router/go_router.dart';

import 'app_services.dart';
import 'features/agent/presentation/kiu_builder_page.dart';
import 'features/auth/presentation/login_page.dart';
import 'features/auth/presentation/owner_admin_bridge.dart';
import 'features/products/presentation/admin_home_page.dart';
import 'features/storefront/presentation/storefront_page.dart';
import 'features/stores/presentation/admin_login_page.dart';
import 'features/stores/presentation/create_store_page.dart';
import 'features/stores/presentation/my_stores_page.dart';
import 'features/stores/presentation/welcome_page.dart';

/// Hash-based URLs (default on Flutter Web): `/#/s/{slug}` works on any static host.
GoRouter buildRouter(AppServices services, {String initialLocation = '/'}) =>
    GoRouter(
      initialLocation: initialLocation,
      refreshListenable: Listenable.merge([services.session, services.auth]),
      redirect: (context, state) {
        final loc = state.matchedLocation;
        final signedIn = services.auth.currentUser != null;
        if ((loc == '/kiu' || loc == '/mis-tiendas') && !signedIn) {
          return '/entrar';
        }
        if (loc == '/entrar' && signedIn) return '/kiu';
        if (loc == '/admin' && !services.session.isSignedIn) {
          return signedIn ? '/mi-tienda' : '/clave';
        }
        return null;
      },
      routes: [
        GoRoute(
          path: '/',
          builder: (_, _) => WelcomePage(services: services),
        ),
        GoRoute(
          path: '/entrar',
          builder: (_, _) => LoginPage(services: services),
        ),
        GoRoute(
          path: '/kiu',
          // `?sesion=<id>` keeps building that store; `?nueva=1` opens another
          // one (KPOP-MULTI-001). Without them, the latest conversation.
          builder: (_, state) => KiuBuilderPage(
            services: services,
            sessionId: _param(state, 'sesion'),
            newStore: state.uri.queryParameters['nueva'] == '1',
          ),
        ),
        GoRoute(
          path: '/mis-tiendas',
          builder: (_, _) => MyStoresPage(services: services),
        ),
        GoRoute(
          path: '/mi-tienda',
          // `?tienda=<slug>` administers that store; without it, the primary.
          builder: (_, state) => OwnerAdminBridge(
            key: ValueKey(state.uri.query),
            services: services,
            slug: _param(state, 'tienda'),
          ),
        ),
        // POC flows (kept): anonymous creation and the kp_ key login.
        GoRoute(
          path: '/crear',
          builder: (_, _) => CreateStorePage(services: services),
        ),
        GoRoute(
          path: '/clave',
          builder: (_, _) => AdminLoginPage(services: services),
        ),
        GoRoute(
          path: '/admin',
          builder: (_, _) => AdminHomePage(services: services),
        ),
        GoRoute(
          path: '/s/:slug',
          builder: (_, state) => StorefrontPage(
            key: ValueKey(state.pathParameters['slug']),
            services: services,
            slug: state.pathParameters['slug']!,
          ),
        ),
      ],
    );

/// A non-empty query parameter, or null.
String? _param(GoRouterState state, String name) {
  final v = state.uri.queryParameters[name]?.trim();
  return v == null || v.isEmpty ? null : v;
}
