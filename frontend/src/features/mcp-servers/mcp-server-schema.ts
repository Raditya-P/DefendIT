import { z } from 'zod';

import type { McpServerFragmentFragment, McpServerInput } from '@/graphql/types';

import { McpTransport } from '@/graphql/types';
import { t } from '@/lib/i18n';

// MUST stay in sync with the backend: backend/pkg/graph/mcp.go and backend/pkg/mcp/mcp.go.
export const SERVER_NAME_LIMIT = 24;
export const SERVER_DESCRIPTION_LIMIT = 300;
export const SERVER_URL_LIMIT = 2000;
export const SERVER_HEADERS_LIMIT = 20;

export interface McpServerDraft {
    description?: string;
    headerNames: string[];
    name: string;
    transport: McpTransport;
    url: string;
}

export type McpServerFormValues = z.infer<ReturnType<typeof buildMcpServerSchema>>;

const parseUrl = (value: string): null | URL => {
    try {
        return new URL(value);
    } catch {
        return null;
    }
};

/** The server keeps a stored value only for the address it was entered for. */
export const isSameOrigin = (first: string, second: string): boolean => {
    const origin = parseUrl(first.trim())?.origin;

    return !!origin && origin === parseUrl(second.trim())?.origin;
};

export const buildMcpServerSchema = (stored?: Pick<McpServerFragmentFragment, 'headerNames' | 'url'>) =>
    z
        .object({
            description: z
                .string()
                .trim()
                .max(
                    SERVER_DESCRIPTION_LIMIT,
                    t('Description must not exceed {limit} characters', { limit: SERVER_DESCRIPTION_LIMIT }),
                ),
            headers: z.array(z.object({ name: z.string().trim(), value: z.string().trim() })).max(SERVER_HEADERS_LIMIT),
            name: z
                .string()
                .trim()
                .min(1, t('Name is required'))
                .max(SERVER_NAME_LIMIT, t('Name must not exceed {limit} characters', { limit: SERVER_NAME_LIMIT }))
                .regex(/^[\da-z]+(-[\da-z]+)*$/, t('Use lower-case letters, digits and single hyphens')),
            transport: z.enum(McpTransport),
            url: z
                .string()
                .trim()
                .min(1, t('Address is required'))
                .max(SERVER_URL_LIMIT, t('Address must not exceed {limit} characters', { limit: SERVER_URL_LIMIT }))
                .refine((value) => /^https?:\/\/[^/]/i.test(value) && !!parseUrl(value), {
                    abort: true,
                    message: t('Enter an address that starts with https:// or http://'),
                })
                .refine((value) => !parseUrl(value)?.username && !parseUrl(value)?.password, {
                    message: t('Put credentials into a header, not into the address'),
                }),
        })
        .superRefine(({ headers, url }, context) => {
            const seen = new Set<string>();

            headers.forEach(({ name, value }, index) => {
                const complain = (field: 'name' | 'value', message: string) =>
                    context.addIssue({ code: 'custom', message, path: ['headers', index, field] });

                if (!name) {
                    complain('name', t('Header name is required'));

                    return;
                }

                if (seen.has(name.toLowerCase())) {
                    complain('name', t('This header is already in the list'));
                }

                seen.add(name.toLowerCase());

                const isKept = !!stored?.headerNames.includes(name) && isSameOrigin(stored.url, url);

                if (!value && !isKept) {
                    complain(
                        'value',
                        stored?.headerNames.includes(name)
                            ? t('Enter it again for the new address')
                            : t('Value is required'),
                    );
                }
            });
        });

export const toMcpServerInput = (values: McpServerFormValues, enabled: boolean): McpServerInput => ({
    ...values,
    enabled,
    headers: values.headers.map(({ name, value }) => (value ? { name, value } : { name })),
});

/** The input that leaves everything about a server as it is. */
export const keepMcpServer = (server: McpServerFragmentFragment): McpServerInput => ({
    description: server.description,
    enabled: server.enabled,
    headers: server.headerNames.map((name) => ({ name })),
    name: server.name,
    transport: server.transport,
    url: server.url,
});
