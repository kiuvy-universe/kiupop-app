import 'core/auth/auth_gateway.dart';
import 'core/network/api_client.dart';
import 'core/platform/platform_actions.dart';
import 'core/theme/theme_controller.dart';
import 'features/agent/data/agent_api.dart';
import 'features/catalog/data/catalog_api.dart';
import 'features/funnel/funnel_api.dart';
import 'features/products/data/products_api.dart';
import 'features/session/admin_session.dart';
import 'features/storefront/data/storefront_api.dart';
import 'features/stores/data/me_api.dart';
import 'features/stores/data/stores_api.dart';
import 'features/voice/data/speech_api.dart';
import 'features/voice/data/voice_io.dart';

/// Everything the UI depends on, built once in main() (constructor injection).
class AppServices {
  AppServices({
    required ApiClient api,
    required this.platform,
    required this.publicBase,
    required this.auth,
    AdminSession? session,
    ThemeController? theme,
    VoiceIO? voice,
  }) : _api = api,
       stores = StoresApi(api),
       me = MeApi(api, auth),
       products = ProductsApi(api),
       catalog = CatalogApi(api),
       storefront = StorefrontApi(api),
       agent = AgentApi(api, auth),
       speech = SpeechApi(api, auth),
       funnel = FunnelApi(api, auth),
       voice = voice ?? VoiceIO.live(),
       session = session ?? AdminSession(),
       theme = theme ?? ThemeController() {
    // A chosen store belongs to the signed-in owner: forget it on sign-out.
    auth.addListener(() {
      if (auth.currentUser == null) selectStore(null);
    });
    this.session.addListener(() {
      if (!this.session.isSignedIn) selectStore(null);
    });
  }

  final ApiClient _api;
  final StoresApi stores;

  /// The account's stores (Mis tiendas, KPOP-MULTI-001).
  final MeApi me;
  final ProductsApi products;
  final CatalogApi catalog;
  final StorefrontApi storefront;
  final AgentApi agent;
  final SpeechApi speech;
  final FunnelApi funnel;

  /// Microphone and playback for voice notes (fakes in widget tests).
  final VoiceIO voice;
  final AuthGateway auth;
  final AdminSession session;
  final PlatformActions platform;
  final ThemeController theme;

  /// Origin where the web app is served (for shareable links).
  final Uri publicBase;

  /// The store admin requests are for (`X-KiuPop-Store`); null = primary.
  String? get selectedStore => _api.storeSlug;
  void selectStore(String? slug) => _api.storeSlug = slug;

  /// Public catalog link. Hash routing keeps deep links working on any static host.
  Uri storeLink(String slug) =>
      publicBase.replace(path: '/', fragment: '/s/$slug');
}
