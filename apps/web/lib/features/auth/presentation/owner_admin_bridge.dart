import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../../app_services.dart';
import '../../../core/network/api_client.dart';
import '../../../core/widgets/common.dart';
import '../../../l10n/app_localizations.dart';

/// Lets a signed-in owner open the existing admin (photos, edits) with the same
/// login: the server resolves the store from the verified ID token.
/// `/mi-tienda?tienda=<slug>` picks one of the owner's stores (KPOP-MULTI-001,
/// sent as `X-KiuPop-Store`); without it the server uses the primary store.
class OwnerAdminBridge extends StatefulWidget {
  const OwnerAdminBridge({super.key, required this.services, this.slug});
  final AppServices services;
  final String? slug;
  @override
  State<OwnerAdminBridge> createState() => _OwnerAdminBridgeState();
}

class _OwnerAdminBridgeState extends State<OwnerAdminBridge> {
  ApiFailure<Object?>? _failure;

  @override
  void initState() {
    super.initState();
    _go();
  }

  Future<void> _go() async {
    setState(() => _failure = null);
    widget.services.selectStore(widget.slug);
    final token = await widget.services.auth.idToken();
    if (!mounted) return;
    if (token == null) {
      context.go('/entrar');
      return;
    }
    final res = await widget.services.stores.current(token);
    if (!mounted) return;
    switch (res) {
      case ApiSuccess(:final value):
        widget.services.session.signIn(
          token: token,
          store: value.store,
          aiEnabled: value.aiEnabled,
        );
        context.go('/admin');
      case final ApiFailure<Object?> f:
        setState(() => _failure = f);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final f = _failure;
    final missing = f?.statusCode == 404;
    // A store picked in «Mis tiendas» that is not there any more goes back to
    // the list; without a pick the account has no store yet.
    final picked = widget.slug != null;
    return Scaffold(
      body: SafeArea(
        child: f == null
            ? Center(
                child: CircularProgressIndicator(
                  semanticsLabel: l10n.openingAdmin,
                ),
              )
            : MessageState(
                icon: Icons.storefront_outlined,
                title: missing
                    ? (picked ? l10n.storeNotInAccount : l10n.noStoreYet)
                    : l10n.loadCatalogError,
                body: missing && !picked
                    ? l10n.noStoreYetBody
                    : failureMessage(context, f),
                actionLabel: missing
                    ? (picked ? l10n.myStoresTitle : l10n.createWithKiu)
                    : l10n.retry,
                onAction: missing
                    ? () => context.go(picked ? '/mis-tiendas' : '/kiu')
                    : _go,
              ),
      ),
    );
  }
}
