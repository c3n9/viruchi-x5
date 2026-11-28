import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/page_layout.dart';
import '../../../core/theme.dart';
import '../application/draft_controller.dart';
import '../domain/order_draft.dart';

class ReviewScreen extends ConsumerWidget {
  const ReviewScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final state = ref.watch(draftProvider);
    final draft = state.asData?.value;
    return PageLayout(
      appBar: AppBar(title: const Text('Черновик')),
      children: [
        if (state.isLoading)
          const Center(child: CircularProgressIndicator())
        else if (state.hasError)
          const Text('Черновик недоступен. Попробуйте открыть его ещё раз.')
        else if (draft == null)
          Text(
            'Пока нет сохранённой заявки',
            style: theme.textTheme.headlineSmall,
          )
        else ...[
          Text('Черновик сохранён', style: theme.textTheme.headlineLarge),
          const SizedBox(height: 10),
          const Text('Черновик доступен до перезапуска приложения.'),
          const SizedBox(height: 20),
          SectionCard(
            color: VyruchiColors.lime,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  draft.recipient == Recipient.self
                      ? 'Для себя'
                      : 'Для близкого',
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w800,
                  ),
                ),
                const SizedBox(height: 5),
                Text(draft.address),
              ],
            ),
          ),
          const SizedBox(height: 14),
          SectionCard(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'Список покупок',
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w800,
                  ),
                ),
                const SizedBox(height: 8),
                for (final product in draft.items)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 4),
                    child: Text(product),
                  ),
              ],
            ),
          ),
        ],
        const SizedBox(height: 22),
        if (draft != null) ...[
          FilledButton(
            onPressed: () => context.push('/demo', extra: draft),
            child: const Text('Перейти к бюджету и оплате'),
          ),
          const SizedBox(height: 10),
        ],
        FilledButton(
          onPressed: () => context.go('/'),
          child: const Text('На главную'),
        ),
      ],
    );
  }
}
