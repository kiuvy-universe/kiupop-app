import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../../app_services.dart';
import '../../../core/network/api_client.dart';
import '../../../core/theme/app_theme.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/kpop_components.dart';
import '../../../core/widgets/settings_sheet.dart';
import '../../../l10n/app_localizations.dart';
import '../data/store_models.dart';

/// «Mis tiendas» (KPOP-MULTI-001): every store of the account, which one is
/// the primary, and the next step for each (keep building with Kiu, manage,
/// make primary, archive a draft) plus «Crear otra tienda».
class MyStoresPage extends StatefulWidget {
  const MyStoresPage({super.key, required this.services});
  final AppServices services;

  @override
  State<MyStoresPage> createState() => _MyStoresPageState();
}

/// The last action that failed: what to show and how to try again.
typedef _Problem = ({String message, VoidCallback? retry});

class _MyStoresPageState extends State<MyStoresPage> {
  static const _newKey = '\u0000new';

  List<OwnedStore>? _stores;
  ApiFailure<Object?>? _loadFailure;
  bool _loading = false;

  /// The action in flight: [_newKey] while creating a store, otherwise
  /// `primary:<slug>` or `archive:<slug>`.
  String? _busy;
  _Problem? _problem;

  AppServices get _s => widget.services;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadFailure = null;
    });
    final res = await _s.me.stores();
    if (!mounted) return;
    setState(() {
      _loading = false;
      switch (res) {
        case ApiSuccess(:final value):
          _stores = value;
        case final ApiFailure<List<OwnedStore>> f:
          _loadFailure = f;
      }
    });
  }

  /// Runs one action with visible progress; a failure stays on screen with
  /// its retry until the next action. Null when another action is running.
  Future<ApiResult<T>?> _act<T>(
    String key,
    Future<ApiResult<T>> Function() call, {
    required VoidCallback retry,
  }) async {
    if (_busy != null) return null;
    setState(() {
      _busy = key;
      _problem = null;
    });
    final res = await call();
    if (!mounted) return null;
    setState(() {
      _busy = null;
      if (res case final ApiFailure<T> f) {
        _problem = (
          message: failureMessage(context, f),
          // At the limit, trying again cannot help: the message says why.
          retry: f.code == 'store_limit' ? null : retry,
        );
      }
    });
    return res;
  }

  Future<void> _create() async {
    final res = await _act(
      _newKey,
      () => _s.agent.start(newStore: true),
      retry: _create,
    );
    if (res case ApiSuccess(:final value) when mounted) {
      context.go(
        Uri(path: '/kiu', queryParameters: {'sesion': value.id}).toString(),
      );
    }
  }

  void _continue(OwnedStore store) => context.go(
    Uri(path: '/kiu', queryParameters: {'sesion': store.sessionId}).toString(),
  );

  void _manage(OwnedStore store) => context.go(
    Uri(path: '/mi-tienda', queryParameters: {'tienda': store.slug}).toString(),
  );

  Future<void> _makePrimary(OwnedStore store) async {
    final l10n = AppLocalizations.of(context);
    final res = await _act(
      'primary:${store.slug}',
      () => _s.me.setPrimary(store.slug),
      retry: () => _makePrimary(store),
    );
    if (res is! ApiSuccess<void> || !mounted) return;
    showSnack(context, l10n.storePrimaryDone(store.name));
    await _load();
  }

  Future<void> _confirmArchive(OwnedStore store) async {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        scrollable: true,
        icon: const Icon(Icons.archive_outlined),
        title: Text(l10n.storeArchiveTitle),
        content: Text(l10n.storeArchiveBody(store.name)),
        actions: [
          TextButton(
            key: const Key('archive-cancel'),
            onPressed: () => Navigator.of(ctx).pop(false),
            child: Text(l10n.cancel),
          ),
          FilledButton(
            key: const Key('archive-confirm'),
            style: FilledButton.styleFrom(
              backgroundColor: scheme.error,
              foregroundColor: scheme.onError,
            ),
            onPressed: () => Navigator.of(ctx).pop(true),
            child: Text(l10n.storeArchiveConfirm),
          ),
        ],
      ),
    );
    if (ok == true && mounted) await _archive(store);
  }

  Future<void> _archive(OwnedStore store) async {
    final l10n = AppLocalizations.of(context);
    final res = await _act(
      'archive:${store.slug}',
      () => _s.me.archive(store.slug),
      retry: () => _archive(store),
    );
    if (res is! ApiSuccess<void> || !mounted) return;
    showSnack(context, l10n.storeArchived(store.name));
    await _load();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return KPopScaffold(
      appBar: AppBar(
        title: Text(l10n.myStoresTitle),
        actions: [
          KPopSettingsButton(
            theme: _s.theme,
            onSignOut: () async {
              _s.session.signOut();
              await _s.auth.signOut();
              if (mounted) this.context.go('/');
            },
          ),
          const SizedBox(width: KPopSpace.xxs),
        ],
      ),
      body: _body(l10n),
    );
  }

  Widget _body(AppLocalizations l10n) {
    final stores = _stores;
    final f = _loadFailure;
    if (stores == null && f != null) {
      return MessageState(
        icon: Icons.cloud_off_rounded,
        title: l10n.myStoresLoadError,
        body: failureMessage(context, f),
        actionLabel: l10n.retry,
        onAction: _load,
      );
    }
    if (stores == null) {
      return Center(
        child: CircularProgressIndicator(semanticsLabel: l10n.myStoresLoading),
      );
    }
    final text = Theme.of(context).textTheme;
    final scheme = Theme.of(context).colorScheme;
    final problem = _problem;
    final creating = _busy == _newKey;
    return Column(
      children: [
        // Refreshing after an action keeps the list and says it is working.
        SizedBox(
          height: 4,
          child: _loading
              ? LinearProgressIndicator(semanticsLabel: l10n.myStoresLoading)
              : null,
        ),
        // A failed refresh keeps the list on screen, with its retry.
        if (f != null)
          PageBody(
            child: _ProblemBanner(
              key: const Key('my-stores-load-problem'),
              message: failureMessage(context, f),
              retryLabel: l10n.retry,
              onRetry: _load,
            ),
          ),
        Expanded(
          child: ListView(
            padding: const EdgeInsets.only(
              top: KPopSpace.md,
              bottom: KPopSpace.xl,
            ),
            children: [
              PageBody(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (stores.isEmpty) ...[
                      const SizedBox(height: KPopSpace.lg),
                      const Center(
                        child: KPopIconBubble(
                          icon: Icons.storefront_outlined,
                          tint: KPopTint.lavender,
                          size: 72,
                        ),
                      ),
                      const SizedBox(height: KPopSpace.md),
                      Semantics(
                        header: true,
                        child: Text(
                          l10n.noStoreYet,
                          textAlign: TextAlign.center,
                          style: text.titleLarge,
                        ),
                      ),
                      const SizedBox(height: KPopSpace.xs),
                      Text(
                        l10n.noStoreYetBody,
                        textAlign: TextAlign.center,
                        style: text.bodyMedium?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ] else
                      Text(
                        l10n.myStoresIntro,
                        style: text.bodyMedium?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    const SizedBox(height: KPopSpace.md),
                    if (problem != null) ...[
                      _ProblemBanner(
                        key: const Key('my-stores-problem'),
                        message: problem.message,
                        retryLabel: l10n.retry,
                        onRetry: problem.retry,
                      ),
                      const SizedBox(height: KPopSpace.md),
                    ],
                    _ActionButton(
                      key: const Key('create-store'),
                      label: creating
                          ? l10n.creatingStore
                          : stores.isEmpty
                          ? l10n.createStoreCta
                          : l10n.createAnotherStore,
                      icon: Icons.add_business_outlined,
                      tone: KPopButtonTone.primary,
                      busy: creating,
                      expand: true,
                      onPressed: _busy == null ? _create : null,
                    ),
                    for (final store in stores) ...[
                      const SizedBox(height: KPopSpace.md),
                      _StoreCard(
                        key: Key('store-${store.slug}'),
                        store: store,
                        busy: switch (_busy?.split(':')) {
                          [final action, final slug] when slug == store.slug =>
                            action,
                          _ => null,
                        },
                        enabled: _busy == null,
                        onContinue: () => _continue(store),
                        onManage: () => _manage(store),
                        onMakePrimary: () => _makePrimary(store),
                        onArchive: () => _confirmArchive(store),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _StoreCard extends StatelessWidget {
  const _StoreCard({
    super.key,
    required this.store,
    required this.busy,
    required this.enabled,
    required this.onContinue,
    required this.onManage,
    required this.onMakePrimary,
    required this.onArchive,
  });

  final OwnedStore store;

  /// This store's action in flight: `primary` or `archive`.
  final String? busy;

  /// False while any action runs (one at a time).
  final bool enabled;
  final VoidCallback onContinue;
  final VoidCallback onManage;
  final VoidCallback onMakePrimary;
  final VoidCallback onArchive;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final text = Theme.of(context).textTheme;
    final scheme = Theme.of(context).colorScheme;
    final s = store;
    VoidCallback? on(VoidCallback f) => enabled ? f : null;
    return Semantics(
      container: true,
      child: KPopSurface(
        padding: const EdgeInsets.all(KPopSpace.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                KPopIconBubble(
                  icon: s.published
                      ? Icons.storefront_rounded
                      : Icons.edit_note_rounded,
                  tint: s.published ? KPopTint.mint : KPopTint.butter,
                ),
                const SizedBox(width: KPopSpace.sm),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Semantics(
                        header: true,
                        child: Text(s.name, style: text.titleMedium),
                      ),
                      const SizedBox(height: KPopSpace.xxs),
                      Wrap(
                        spacing: KPopSpace.xxs,
                        runSpacing: KPopSpace.xxs,
                        children: [
                          _Tag(
                            label: s.published
                                ? l10n.storeStatusPublished
                                : l10n.storeStatusDraft,
                            tint: s.published ? KPopTint.mint : KPopTint.butter,
                          ),
                          if (s.primary)
                            _Tag(
                              key: const Key('primary-badge'),
                              label: l10n.storePrimaryBadge,
                              icon: Icons.star_rounded,
                              tint: KPopTint.lavender,
                            ),
                          if (s.planActive)
                            _Tag(
                              label: l10n.storePlanActive,
                              icon: Icons.verified_outlined,
                              tint: KPopTint.babyBlue,
                            ),
                        ],
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: KPopSpace.sm),
            Wrap(
              spacing: KPopSpace.xs,
              runSpacing: KPopSpace.xs,
              children: [
                if (!s.published && s.sessionId != null)
                  _ActionButton(
                    key: Key('store-continue-${s.slug}'),
                    label: l10n.storeContinueWithKiu,
                    icon: Icons.chat_bubble_outline_rounded,
                    tone: KPopButtonTone.tonal,
                    onPressed: on(onContinue),
                  ),
                if (s.published)
                  _ActionButton(
                    key: Key('store-manage-${s.slug}'),
                    label: l10n.storeManage,
                    icon: Icons.inventory_2_outlined,
                    tone: KPopButtonTone.tonal,
                    onPressed: on(onManage),
                  ),
                if (!s.primary)
                  _ActionButton(
                    key: Key('store-primary-${s.slug}'),
                    label: l10n.storeMakePrimary,
                    icon: Icons.star_outline_rounded,
                    tone: KPopButtonTone.outlined,
                    busy: busy == 'primary',
                    onPressed: on(onMakePrimary),
                  ),
                if (s.archivable)
                  _ActionButton(
                    key: Key('store-archive-${s.slug}'),
                    label: l10n.storeArchiveDraft,
                    icon: Icons.archive_outlined,
                    tone: KPopButtonTone.text,
                    color: scheme.error,
                    busy: busy == 'archive',
                    onPressed: on(onArchive),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// A quiet, non-interactive label (status, primary, plan).
class _Tag extends StatelessWidget {
  const _Tag({super.key, required this.label, required this.tint, this.icon});

  final String label;
  final KPopTint tint;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final fg = tint.foreground(scheme);
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: KPopSpace.xs,
        vertical: KPopSpace.xxs / 2,
      ),
      decoration: BoxDecoration(
        color: tint.background(scheme),
        borderRadius: BorderRadius.circular(KPopRadius.chip),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(icon, size: 14, color: fg),
            const SizedBox(width: KPopSpace.xxs),
          ],
          Flexible(
            child: Text(
              label,
              style: Theme.of(context).textTheme.labelMedium
                  ?.copyWith(color: fg),
            ),
          ),
        ],
      ),
    );
  }
}

/// A button that shows its own progress while its action runs.
class _ActionButton extends StatelessWidget {
  const _ActionButton({
    super.key,
    required this.label,
    required this.icon,
    required this.tone,
    required this.onPressed,
    this.busy = false,
    this.expand = false,
    this.color,
  });

  final String label;
  final IconData icon;
  final KPopButtonTone tone;
  final VoidCallback? onPressed;
  final bool busy;
  final bool expand;

  /// Foreground for the text tone (e.g. the error color to archive).
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    final glyph = busy
        ? SizedBox.square(
            dimension: 18,
            child: CircularProgressIndicator(
              strokeWidth: 2,
              semanticsLabel: l10n.storeWorking,
            ),
          )
        : Icon(icon, size: 20);
    final text = Text(label, textAlign: TextAlign.center);
    final press = busy ? null : onPressed;
    final Widget button = switch (tone) {
      KPopButtonTone.primary => FilledButton.icon(
        onPressed: press,
        icon: glyph,
        label: text,
      ),
      KPopButtonTone.tonal => FilledButton.icon(
        onPressed: press,
        style: FilledButton.styleFrom(
          backgroundColor: scheme.secondaryContainer,
          foregroundColor: scheme.onSecondaryContainer,
        ),
        icon: glyph,
        label: text,
      ),
      KPopButtonTone.outlined => OutlinedButton.icon(
        onPressed: press,
        icon: glyph,
        label: text,
      ),
      KPopButtonTone.text => TextButton.icon(
        onPressed: press,
        style: color == null
            ? null
            : TextButton.styleFrom(foregroundColor: color),
        icon: glyph,
        label: text,
      ),
    };
    return expand ? SizedBox(width: double.infinity, child: button) : button;
  }
}

/// A visible, announced failure with its retry.
class _ProblemBanner extends StatelessWidget {
  const _ProblemBanner({
    super.key,
    required this.message,
    required this.retryLabel,
    this.onRetry,
  });

  final String message;
  final String retryLabel;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final fg = scheme.onErrorContainer;
    return Semantics(
      liveRegion: true,
      container: true,
      child: Container(
        padding: const EdgeInsets.fromLTRB(
          KPopSpace.md,
          KPopSpace.sm,
          KPopSpace.xs,
          KPopSpace.sm,
        ),
        decoration: BoxDecoration(
          color: scheme.errorContainer,
          borderRadius: BorderRadius.circular(KPopRadius.tile),
        ),
        child: Row(
          children: [
            Icon(Icons.error_outline_rounded, color: fg, size: 20),
            const SizedBox(width: KPopSpace.sm),
            Expanded(
              child: Text(
                message,
                style: Theme.of(context).textTheme.bodyMedium
                    ?.copyWith(color: fg),
              ),
            ),
            if (onRetry != null)
              TextButton(
                key: const Key('problem-retry'),
                style: TextButton.styleFrom(foregroundColor: fg),
                onPressed: onRetry,
                child: Text(retryLabel),
              ),
          ],
        ),
      ),
    );
  }
}
