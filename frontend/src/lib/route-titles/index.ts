import type { ComponentType } from 'react';

import {
    FlowDocument,
    FlowTemplateDocument,
    KnowledgeDocumentDocument,
    SettingsProvidersDocument,
} from '@/graphql/types';
import { t } from '@/lib/i18n';

import { apolloTitle } from './apollo-title';
import { formatPromptId } from './format-prompt-id';
import { type RouteParams } from './render-title';

export interface RouteTitleHandle {
    title: TitleResolver;
}

/**
 * A `handle.title` value can be one of three forms:
 *   - `string` — fully static, known at build time.
 *   - `(params) => string` — derived synchronously from URL params.
 *   - `ComponentType<{ params }>` — reactive (e.g. subscribes to Apollo
 *     cache for resource-driven titles). Must be produced by `apolloTitle()`
 *     so the marker it attaches lets `DocumentTitle` distinguish a component
 *     from a `(params) => string` resolver at runtime. A hand-rolled component
 *     function will be misdetected as a resolver and called with raw params —
 *     always route reactive titles through `apolloTitle()`.
 */
export type TitleResolver = ((params: RouteParams) => string) | ComponentType<{ params: RouteParams }> | string;

/**
 * Single source of truth for every route's document `<title>`. `app.tsx`
 * imports nothing from Apollo for title purposes — it only spreads handles
 * from this registry onto the matching <Route>.
 */
export const routeTitles = {
    account: { title: t('Account') },
    agentProfiles: { title: t('Agent profiles') },
    apiTokens: { title: t('API Tokens') },
    dashboard: { title: t('Dashboard') },
    flow: {
        title: apolloTitle({
            document: FlowDocument,
            select: (data, { flowId }) =>
                data?.flow?.title && flowId
                    ? t('Flow #{flowId} — {title}', { flowId, title: data.flow.title })
                    : t('Flow'),
            variables: ({ flowId }) => (flowId ? { id: flowId } : null),
        }),
    },
    flowReport: { title: t('Flow report') },
    flows: { title: t('Flows') },
    knowledge: {
        title: apolloTitle({
            document: KnowledgeDocumentDocument,
            select: (data, { knowledgeId }) =>
                knowledgeId === 'new' ? t('New knowledge') : data?.knowledgeDocument?.question || t('Knowledge'),
            variables: ({ knowledgeId }) => (!knowledgeId || knowledgeId === 'new' ? null : { id: knowledgeId }),
        }),
    },
    knowledges: { title: t('Knowledges') },
    login: { title: t('Login') },
    mcpServers: { title: t('MCP servers') },
    newFlow: { title: t('New flow') },
    oauth: { title: 'OAuth' },
    plugins: { title: t('Plugins') },
    prompt: {
        title: (params: RouteParams) => (params.promptId ? formatPromptId(params.promptId) : t('Prompt')),
    },
    prompts: { title: t('Prompts') },

    provider: {
        title: apolloTitle({
            document: SettingsProvidersDocument,
            select: (data, { providerId }) => {
                if (providerId === 'new') {
                    return t('New provider');
                }

                const provider = data?.settingsProviders.userDefined?.find(
                    (candidate) => String(candidate.id) === providerId,
                );

                return provider?.name || t('Provider');
            },
            variables: ({ providerId }) => (providerId === 'new' ? null : {}),
        }),
    },

    providers: { title: t('Providers') },

    reports: { title: t('Report branding') },
    reportTemplate: { title: t('Report template') },
    reportTemplates: { title: t('Report templates') },
    resources: { title: t('Resources') },

    template: {
        title: apolloTitle({
            document: FlowTemplateDocument,
            select: (data, { templateId }) =>
                templateId === 'new' ? t('New template') : data?.flowTemplate?.title || t('Template'),
            variables: ({ templateId }) => (!templateId || templateId === 'new' ? null : { templateId }),
        }),
    },

    templates: { title: t('Templates') },
} as const satisfies Record<string, RouteTitleHandle>;
