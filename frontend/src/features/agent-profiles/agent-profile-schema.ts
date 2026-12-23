import { z } from 'zod';

import type { AgentProfileFragmentFragment, AgentProfileInput } from '@/graphql/types';

import { AgentProfileModel } from '@/graphql/types';
import { t } from '@/lib/i18n';

// MUST stay in sync with the backend: backend/pkg/profiles/profiles.go.
export const KEY_LIMIT = 60;
export const TITLE_LIMIT = 100;
export const DESCRIPTION_LIMIT = 500;
export const ROLE_LIMIT = 20_000;
export const MIN_TOOL_CALLS = 6;
export const MAX_TOOL_CALLS = 10_000;
export const SUBAGENTS_LIMIT = 20;
export const PROFILE_FILE_LIMIT = 100_000;

const KEY_PATTERN = /^[\da-z](?:[\da-z-]{0,58}[\da-z])?$/;

export const modelLabels: Record<AgentProfileModel, string> = {
    [AgentProfileModel.Coder]: t('Developer'),
    [AgentProfileModel.Installer]: t('Installer'),
    [AgentProfileModel.Pentester]: t('Pentester'),
    [AgentProfileModel.PrimaryAgent]: t('Primary agent'),
    [AgentProfileModel.Searcher]: t('Searcher'),
};

export type AgentProfileDraft = Pick<
    AgentProfileFragmentFragment,
    'description' | 'key' | 'maxToolCalls' | 'model' | 'role' | 'subagents' | 'title' | 'tools'
>;

export type AgentProfileFormValues = z.infer<typeof agentProfileSchema>;

export const splitKeys = (value: string): string[] => value.split(/[\s,]+/).filter(Boolean);

// The server counts characters, not UTF-16 units.
const length = (value: string) => [...value].length;

const text = (name: string, limit: number) =>
    z
        .string()
        .trim()
        .min(1, t('{name} is required', { name }))
        .refine((value) => length(value) <= limit, t('{name} must not exceed {limit} characters', { limit, name }));

export const agentProfileSchema = z
    .object({
        description: text(t('Description'), DESCRIPTION_LIMIT),
        key: z
            .string()
            .trim()
            .min(1, 'Key is required')
            .regex(KEY_PATTERN, `Use up to ${KEY_LIMIT} lower-case letters, digits and hyphens inside`),
        maxToolCalls: z
            .string()
            .trim()
            .refine(
                (value) =>
                    !value ||
                    (/^\d+$/.test(value) && Number(value) >= MIN_TOOL_CALLS && Number(value) <= MAX_TOOL_CALLS),
                t('Leave empty or enter {min} to {limit}', { limit: MAX_TOOL_CALLS, min: MIN_TOOL_CALLS }),
            ),
        model: z.enum(AgentProfileModel),
        role: text(t('Role'), ROLE_LIMIT),
        subagents: z.string(),
        title: text(t('Title'), TITLE_LIMIT),
        tools: z.array(z.string()).min(1, t('Choose at least one tool')),
    })
    .superRefine(({ key, subagents }, context) => {
        const keys = splitKeys(subagents);
        const complain = (message: string) => context.addIssue({ code: 'custom', message, path: ['subagents'] });

        if (keys.length > SUBAGENTS_LIMIT) {
            complain(t('Name at most {limit} profiles', { limit: SUBAGENTS_LIMIT }));
        } else if (keys.some((other) => !KEY_PATTERN.test(other))) {
            complain(t('Enter profile keys separated by commas'));
        } else if (keys.includes(key) || new Set(keys).size !== keys.length) {
            complain(t('Name each other profile once'));
        }
    });

export const toFormValues = (draft: AgentProfileDraft | null): AgentProfileFormValues => ({
    description: draft?.description ?? '',
    key: draft?.key ?? '',
    maxToolCalls: draft?.maxToolCalls ? String(draft.maxToolCalls) : '',
    model: draft?.model ?? AgentProfileModel.Pentester,
    role: draft?.role ?? '',
    subagents: draft?.subagents.join(', ') ?? '',
    title: draft?.title ?? '',
    tools: draft?.tools ?? [],
});

export const toAgentProfileInput = (values: AgentProfileFormValues): AgentProfileInput => ({
    ...values,
    maxToolCalls: values.maxToolCalls ? Number(values.maxToolCalls) : null,
    subagents: splitKeys(values.subagents),
});

export const copyOf = (profile: AgentProfileDraft): AgentProfileDraft => ({
    ...profile,
    key: `${profile.key.slice(0, KEY_LIMIT - '-copy'.length).replace(/-+$/, '')}-copy`,
    title: t('{value} (copy)', { value: [...profile.title].slice(0, TITLE_LIMIT - ' (copy)'.length).join('') }),
});
