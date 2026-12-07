import '../network/api_client.dart';
import 'auth_gateway.dart';

/// Calls with a fresh ID token; on 401 refreshes once, and if the provider
/// still rejects the session, signs out (the router sends the user to login).
Future<ApiResult<T>> authedCall<T>(
  AuthGateway auth,
  Future<ApiResult<T>> Function(String token) call,
) async {
  var token = await auth.idToken();
  if (token == null) return _signedOut(auth);
  var res = await call(token);
  if (res case ApiFailure(statusCode: 401)) {
    token = await auth.idToken(force: true);
    if (token == null) return _signedOut(auth);
    res = await call(token);
    if (res case ApiFailure(statusCode: 401)) return _signedOut(auth);
  }
  return res;
}

Future<ApiResult<T>> _signedOut<T>(AuthGateway auth) async {
  await auth.signOut();
  return const ApiFailure(ApiFailureKind.server, statusCode: 401);
}
