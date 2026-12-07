import 'package:flutter_test/flutter_test.dart';
import 'package:kiupop/core/auth/auth_domain.dart';

void main() {
  test('sign-in runs on the domain the page is served from', () {
    expect(authDomainFor('pop.kiuvy.com', 'sample-proj'), 'pop.kiuvy.com');
    expect(authDomainFor('POP.kiuvy.com', 'sample-proj'), 'pop.kiuvy.com');
    expect(
      authDomainFor('sample-proj.web.app', 'sample-proj'),
      'sample-proj.web.app',
    );
  });

  test('any other host keeps the project default domain', () {
    for (final host in ['localhost', '127.0.0.1', 'evil.example.com', '']) {
      expect(authDomainFor(host, 'sample-proj'), 'sample-proj.firebaseapp.com');
    }
  });

  test('phones on a served domain redirect; desktops keep the popup', () {
    expect(
      preferRedirect(
        isMobile: true,
        host: 'pop.kiuvy.com',
        authDomain: authDomainFor('pop.kiuvy.com', 'sample-proj'),
      ),
      isTrue,
    );
    expect(
      preferRedirect(
        isMobile: false,
        host: 'pop.kiuvy.com',
        authDomain: authDomainFor('pop.kiuvy.com', 'sample-proj'),
      ),
      isFalse,
    );
  });

  test('never redirect when the handler lives on another domain', () {
    expect(
      preferRedirect(
        isMobile: true,
        host: 'localhost',
        authDomain: authDomainFor('localhost', 'sample-proj'),
      ),
      isFalse,
    );
  });
}
