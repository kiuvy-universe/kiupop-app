/// Which domain serves the Firebase sign-in handler (`/__/auth/handler`).
///
/// On the sites Firebase Hosting serves, the handler runs on the page's own
/// domain, so the popup or redirect stays first-party. With
/// `<project>.firebaseapp.com` from `pop.kiuvy.com`, browsers that partition
/// storage (Brave, Safari, in-app browsers) lose the sign-in state and Facebook
/// fails with "missing initial state". Any other host (local emulator, tests)
/// keeps the project's default domain.
String authDomainFor(String host, String projectId) {
  final h = host.toLowerCase();
  final served = <String>{
    'pop.kiuvy.com',
    '$projectId.web.app',
    '$projectId.firebaseapp.com',
  };
  return served.contains(h) ? h : '$projectId.firebaseapp.com';
}

/// Whether social sign-in should leave the page (redirect) instead of opening
/// a popup. Phones and tablets open the "popup" as a new tab, and Google's
/// sign-in page cuts it off from the tab that opened it (Cross-Origin-Opener-
/// Policy), so the SDK sees it as closed and the sign-in is dropped without a
/// word. A redirect has no second tab. It is only safe when the handler runs on
/// the page's own domain ([authDomainFor]): otherwise browsers that partition
/// storage lose the sign-in state on the way back.
bool preferRedirect({
  required bool isMobile,
  required String host,
  required String authDomain,
}) => isMobile && host.toLowerCase() == authDomain;
