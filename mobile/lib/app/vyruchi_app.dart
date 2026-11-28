import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../core/theme.dart';
import '../features/demo/demo_home.dart';
import '../features/orders/application/draft_controller.dart';
import '../features/orders/data/memory_draft_repository.dart';
import '../features/orders/domain/order_draft.dart';
import '../features/orders/presentation/draft_screen.dart';
import '../features/orders/presentation/home_screen.dart';
import '../features/orders/presentation/review_screen.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final router = GoRouter(
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => const HomeScreen(),
        routes: [
          GoRoute(
            path: 'demo',
            builder: (context, state) => DemoHome(
              draft: state.extra as OrderDraft?,
              openInbox: state.uri.queryParameters['inbox'] == '1',
            ),
          ),
          GoRoute(
            path: 'order/new',
            builder: (context, state) => const DraftScreen(),
          ),
          GoRoute(
            path: 'draft',
            builder: (context, state) => const ReviewScreen(),
          ),
        ],
      ),
    ],
  );
  ref.onDispose(router.dispose);
  return router;
});

class VyruchiApp extends StatelessWidget {
  const VyruchiApp({super.key});

  @override
  Widget build(BuildContext context) {
    return ProviderScope(
      overrides: [
        draftRepositoryProvider.overrideWith((ref) => MemoryDraftRepository()),
      ],
      child: const _AppView(),
    );
  }
}

class _AppView extends ConsumerWidget {
  const _AppView();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return MaterialApp.router(
      title: 'Выручи',
      debugShowCheckedModeBanner: false,
      theme: vyruchiTheme(),
      locale: const Locale('ru'),
      supportedLocales: const [Locale('ru'), Locale('en')],
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      routerConfig: ref.watch(routerProvider),
    );
  }
}
