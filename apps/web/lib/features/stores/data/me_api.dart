import '../../../core/auth/auth_gateway.dart';
import '../../../core/auth/authed_call.dart';
import '../../../core/network/api_client.dart';
import 'store_models.dart';

/// The signed-in account and its stores (KPOP-MULTI-001). Every call carries
/// a fresh KiuPop ID token.
class MeApi {
  MeApi(this._api, this._auth);
  final ApiClient _api;
  final AuthGateway _auth;

  String _store(String slug) =>
      '/api/v1/me/stores/${Uri.encodeComponent(slug)}';

  Future<ApiResult<List<OwnedStore>>> stores() => authedCall(
    _auth,
    (t) => _api.getJson('/api/v1/me', decodeOwnedStores, token: t),
  );

  /// Marks [slug] as the account's primary store.
  Future<ApiResult<void>> setPrimary(String slug) => authedCall(
    _auth,
    (t) => _api.postAction('${_store(slug)}/primary', token: t),
  );

  /// Archives a never-published draft (409 `store_not_draft` otherwise).
  /// Nothing is deleted; it leaves the list.
  Future<ApiResult<void>> archive(String slug) => authedCall(
    _auth,
    (t) => _api.postAction('${_store(slug)}/archive', token: t),
  );
}
