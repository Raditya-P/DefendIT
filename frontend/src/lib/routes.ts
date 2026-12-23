import { getReturnUrlParam } from '@/lib/utils/auth';

// Build URLs from here instead of hardcoding route strings.

function withQuery(path: string, params: Record<string, string | undefined>): string {
    const search = new URLSearchParams();

    for (const [key, value] of Object.entries(params)) {
        if (value != null) {
            search.set(key, value);
        }
    }

    const query = search.toString();

    return query ? `${path}?${query}` : path;
}

export const routes = {
    dashboard: '/dashboard',

    flow: (id: number | string, { tab }: { tab?: string } = {}) => withQuery(`/flows/${id}`, { tab }),
    flowReport: (id: number | string) => `/flows/${id}/report`,
    flows: '/flows',

    knowledge: (id: number | string) => `/knowledges/${id}`,
    knowledges: '/knowledges',
    login: (fromPath?: string) => `/login${fromPath ? getReturnUrlParam(fromPath) : ''}`,
    newFlow: '/flows/new',
    newKnowledge: '/knowledges/new',
    newTemplate: '/templates/new',

    oauthResult: '/oauth/result',
    resources: '/resources',

    root: '/',
    settings: {
        account: '/settings/account',
        agentProfiles: '/settings/agent-profiles',
        apiTokens: '/settings/api-tokens',
        mcpServers: '/settings/mcp-servers',
        newProvider: ({ id, type }: { id?: string; type?: string } = {}) =>
            withQuery('/settings/providers/new', { id, type }),
        plugins: '/settings/plugins',
        prompt: (name: string) => `/settings/prompts/${name}`,
        prompts: '/settings/prompts',
        provider: (id: string) => `/settings/providers/${id}`,
        providers: '/settings/providers',
        reports: '/settings/reports',
        reportTemplate: (id: string) => `/settings/report-templates/${id}`,
        reportTemplates: '/settings/report-templates',
        root: '/settings',
    },

    template: (id: number | string) => `/templates/${id}`,

    templates: '/templates',
} as const;
