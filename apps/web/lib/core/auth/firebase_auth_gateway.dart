import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart';
import 'package:firebase_core/firebase_core.dart';
import 'package:flutter/foundation.dart';

import 'auth_domain.dart';
import 'auth_gateway.dart';

/// Firebase Auth for a KiuPop-dedicated project. Locally it talks to the
/// Firebase Auth Emulator (project demo-kiupop: no real accounts, no network).
class FirebaseAuthGateway extends AuthGateway {
  FirebaseAuthGateway._(
    this._auth,
    this._mode,
    this._facebook,
    this._redirect,
  ) {
    _sub = _auth.idTokenChanges().listen((u) {
      _user = u;
      if (u == null) _forcedOut = false;
      if (!_ready.isCompleted) _ready.complete();
      notifyListeners();
    });
  }

  /// Initialises Firebase from build-time defines (no secrets: web API keys are public identifiers).
  static Future<FirebaseAuthGateway> create({
    required String projectId,
    required String apiKey,
    required String appId,
    String emulatorHost = '',
    bool facebookEnabled = false,
  }) async {
    await Firebase.initializeApp(
      options: FirebaseOptions(
        apiKey: apiKey,
        appId: appId,
        // The sender id is the project number, the second part of the app id.
        messagingSenderId:
            appId.split(':').elementAtOrNull(1) ?? '000000000000',
        projectId: projectId,
        authDomain: kIsWeb
            ? authDomainFor(Uri.base.host, projectId)
            : '$projectId.firebaseapp.com',
      ),
    );
    final auth = FirebaseAuth.instance;
    const mode = 'firebase'; // local emulator: see EmulatorAuthGateway
    await auth.setPersistence(Persistence.LOCAL);
    final redirect =
        kIsWeb &&
        preferRedirect(
          isMobile:
              defaultTargetPlatform == TargetPlatform.android ||
              defaultTargetPlatform == TargetPlatform.iOS,
          host: Uri.base.host,
          authDomain: authDomainFor(Uri.base.host, projectId),
        );
    final gateway = FirebaseAuthGateway._(
      auth,
      mode,
      facebookEnabled,
      redirect,
    );
    if (kIsWeb) unawaited(gateway._completeRedirect());
    return gateway;
  }

  final FirebaseAuth _auth;
  final String _mode;
  final bool _facebook;

  /// Phones sign in with a full-page redirect (see [preferRedirect]).
  final bool _redirect;
  AuthFailure? _redirectFailure;
  final _ready = Completer<void>();
  late final StreamSubscription<User?> _sub;
  User? _user;

  /// Set when we signed the user out but the SDK could not (its local state can
  /// be stale, e.g. the emulator was reset). Cleared by the next real sign-in.
  bool _forcedOut = false;

  @override
  Future<void> get ready => _ready.future;

  @override
  AuthFailure? takeRedirectFailure() {
    final f = _redirectFailure;
    _redirectFailure = null;
    return f;
  }

  /// Back from a Google/Facebook redirect: the SDK already signed the user in;
  /// here we only surface a failure (e.g. account exists with another
  /// provider) and apply the Facebook email rule.
  Future<void> _completeRedirect() async {
    try {
      await _requireFacebookEmail(await _auth.getRedirectResult());
    } on FirebaseAuthException catch (e) {
      _redirectFailure = _failureFor(e.code);
      notifyListeners();
    } on AuthException catch (e) {
      _redirectFailure = e.failure;
      notifyListeners();
    } on Object {
      // No pending redirect or the SDK could not read it: nothing to report.
    }
  }

  /// Popup on desktop, redirect on phones; a blocked popup falls back to the
  /// redirect instead of failing.
  Future<UserCredential?> _socialSignIn(AuthProvider provider) async {
    if (!kIsWeb) return _auth.signInWithProvider(provider);
    if (_redirect) {
      await _auth.signInWithRedirect(provider);
      return null; // the page navigates away; the result is read on return
    }
    try {
      return await _auth.signInWithPopup(provider);
    } on FirebaseAuthException catch (e) {
      if (e.code != 'popup-blocked') rethrow;
      await _auth.signInWithRedirect(provider);
      return null;
    }
  }

  /// The SDK's live user (not a cached copy), so a session the provider
  /// dropped is never shown as signed in.
  @override
  AuthUser? get currentUser {
    if (_forcedOut) return null;
    final u = _auth.currentUser ?? _user;
    if (_auth.currentUser == null) _user = null;
    if (u == null) return null;
    return AuthUser(uid: u.uid, email: u.email ?? '', name: u.displayName);
  }

  @override
  String get mode => _mode;

  @override
  bool get googleEnabled => true;

  @override
  bool get facebookEnabled => _facebook;

  @override
  Future<String?> idToken({bool force = false}) async {
    if (_forcedOut) return null;
    try {
      return await _auth.currentUser
          ?.getIdToken(force)
          .timeout(const Duration(seconds: 6));
    } on Object {
      return null; // refresh token revoked, provider reset or offline: sign in again
    }
  }

  Future<void> _guard(Future<void> Function() f) async {
    try {
      await f();
      _forcedOut = false;
      _user = _auth.currentUser;
      notifyListeners();
    } on FirebaseAuthException catch (e) {
      throw AuthException(_failureFor(e.code));
    }
  }

  static AuthFailure _failureFor(String code) => switch (code) {
    'invalid-credential' ||
    'wrong-password' ||
    'user-not-found' ||
    'invalid-login-credentials' => AuthFailure.invalidCredentials,
    'email-already-in-use' => AuthFailure.emailInUse,
    'weak-password' => AuthFailure.weakPassword,
    'invalid-email' => AuthFailure.invalidEmail,
    'popup-closed-by-user' ||
    'cancelled-popup-request' ||
    'web-context-canceled' => AuthFailure.popupClosed,
    'popup-blocked' => AuthFailure.popupBlocked,
    'account-exists-with-different-credential' ||
    'credential-already-in-use' => AuthFailure.accountExists,
    'operation-not-allowed' => AuthFailure.providerDisabled,
    'network-request-failed' => AuthFailure.network,
    _ => AuthFailure.unknown,
  };

  /// Google like Kiuvy POS: account chooser every time. Desktop web uses a
  /// popup, phone browsers a redirect; Android hands off to the system browser.
  @override
  Future<void> signInWithGoogle({String? testEmail, String? testName}) =>
      _guard(() async {
        final google = GoogleAuthProvider()
          ..setCustomParameters({'prompt': 'select_account'});
        await _socialSignIn(google);
      });

  /// Facebook like Kiuvy POS (KAU-FB-001): the email is required; an account
  /// that comes back without one is removed and refused.
  @override
  Future<void> signInWithFacebook() async {
    if (!_facebook) throw const AuthException(AuthFailure.providerDisabled);
    await _guard(() async {
      final fb = FacebookAuthProvider()..addScope('email');
      await _requireFacebookEmail(await _socialSignIn(fb));
    });
  }

  Future<void> _requireFacebookEmail(UserCredential? cred) async {
    final user = cred?.user;
    if (cred == null || user == null) return;
    if (cred.additionalUserInfo?.providerId != 'facebook.com') return;
    if ((user.email ?? '').isNotEmpty) return;
    if (cred.additionalUserInfo?.isNewUser ?? false) {
      await user.delete().catchError((Object _) {});
    }
    await _auth.signOut();
    throw const AuthException(AuthFailure.facebookEmailRequired);
  }

  @override
  Future<void> signInWithEmail(String email, String password) => _guard(
    () async =>
        _auth.signInWithEmailAndPassword(email: email, password: password),
  );

  /// New accounts get the verification email right away (not required to
  /// keep going, like Kiuvy POS).
  @override
  Future<void> registerWithEmail(String email, String password) =>
      _guard(() async {
        final cred = await _auth.createUserWithEmailAndPassword(
          email: email,
          password: password,
        );
        unawaited(cred.user?.sendEmailVerification().catchError((Object _) {}));
      });

  @override
  Future<void> sendPasswordReset(String email) async {
    try {
      await _auth.sendPasswordResetEmail(email: email.trim());
    } on FirebaseAuthException catch (e) {
      switch (e.code) {
        case 'user-not-found':
          return; // never reveal whether an account exists
        case 'invalid-email':
          throw const AuthException(AuthFailure.invalidEmail);
        case 'network-request-failed':
          throw const AuthException(AuthFailure.network);
        default:
          throw const AuthException(AuthFailure.unknown);
      }
    }
  }

  @override
  Future<void> signOut() async {
    _forcedOut = true;
    _user = null;
    notifyListeners(); // the router re-evaluates guards right away
    try {
      await _auth.signOut().timeout(const Duration(seconds: 6));
    } on Object {
      // Local sign-out already happened; the SDK clears itself on next sign-in.
    }
  }

  @override
  void dispose() {
    _sub.cancel();
    super.dispose();
  }
}
