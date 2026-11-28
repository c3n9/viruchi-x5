import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/page_layout.dart';
import '../../../core/theme.dart';
import '../application/draft_controller.dart';

class HomeScreen extends ConsumerWidget {
  const HomeScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final draft = ref.watch(draftProvider).asData?.value;
    return PageLayout(
      appBar: AppBar(
        titleSpacing: 20,
        title: Image.asset(
          'assets/brand/wordmark.png',
          height: 33,
          semanticLabel: 'Выручи',
        ),
      ),
      children: [
        Text('Зелёный посёлок · демо', style: theme.textTheme.bodyMedium),
        const SizedBox(height: 20),
        Text('Что сделаем сегодня?', style: theme.textTheme.headlineLarge),
        const SizedBox(height: 8),
        Text(
          'Когда доставки рядом нет, может выручить сосед, которому по пути.',
          style: theme.textTheme.bodyLarge?.copyWith(
            color: VyruchiColors.muted,
          ),
        ),
        const SizedBox(height: 22),
        SectionCard(
          color: VyruchiColors.forest,
          padding: const EdgeInsets.all(20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              LayoutBuilder(
                builder: (context, constraints) {
                  final text = Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Попросить о помощи',
                        style: theme.textTheme.headlineSmall?.copyWith(
                          color: Colors.white,
                        ),
                      ),
                      const SizedBox(height: 7),
                      Text(
                        'Соберите список для себя или близкого.',
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: VyruchiColors.lime,
                        ),
                      ),
                    ],
                  );
                  if (constraints.maxWidth < 270 ||
                      MediaQuery.textScalerOf(context).scale(16) > 23) {
                    return text;
                  }
                  return Row(
                    children: [
                      Expanded(child: text),
                      const SizedBox(width: 12),
                      Image.asset(
                        'assets/brand/groceries.webp',
                        height: 105,
                        width: 105,
                        fit: BoxFit.contain,
                        excludeFromSemantics: true,
                      ),
                    ],
                  );
                },
              ),
              const SizedBox(height: 12),
              FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: VyruchiColors.lime,
                  foregroundColor: VyruchiColors.forest,
                ),
                onPressed: () => context.push('/order/new'),
                child: const Text('Создать заявку'),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        FilledButton.tonalIcon(
          onPressed: () => context.push('/demo'),
          icon: const Icon(Icons.groups_2_outlined),
          label: const Text('Открыть приложение'),
        ),
        const SizedBox(height: 16),
        SectionCard(
          color: VyruchiColors.warm,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                draft == null ? 'Кто может оформить заявку' : 'Ваш черновик',
                style: theme.textTheme.titleMedium?.copyWith(
                  fontWeight: FontWeight.w800,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                draft == null
                    ? 'Вы можете попросить о покупке сами. Близкий может сделать это по вашей просьбе.'
                    : draft.address,
              ),
              if (draft != null)
                TextButton(
                  onPressed: () => context.push('/draft'),
                  child: const Text('Открыть черновик'),
                ),
            ],
          ),
        ),
      ],
    );
  }
}
