import { describe, expect, it } from 'vitest';

import { AgentProfileModel } from '@/graphql/types';

import type { AgentProfileDraft, AgentProfileFormValues } from './agent-profile-schema';

import { agentProfileSchema, copyOf, toAgentProfileInput, toFormValues } from './agent-profile-schema';

const values = (overrides: Partial<AgentProfileFormValues> = {}): AgentProfileFormValues => ({
    description: 'd',
    key: 'mine',
    maxToolCalls: '',
    model: AgentProfileModel.Coder,
    role: 'r',
    subagents: '',
    title: 'Mine',
    tools: ['file'],
    ...overrides,
});

const refused = (overrides: Partial<AgentProfileFormValues>) =>
    agentProfileSchema.safeParse(values(overrides)).error?.issues.map(({ path }) => path[0]) ?? [];

describe('agentProfileSchema', () => {
    it('takes what the server takes', () => {
        expect(refused({})).toEqual([]);
        expect(refused({ key: 'a'.repeat(60), maxToolCalls: '6', title: '🔒'.repeat(100) })).toEqual([]);
    });

    it.each([
        ['key', { key: 'Mine' }],
        ['key', { key: 'mine-' }],
        ['key', { key: 'a'.repeat(61) }],
        ['title', { title: ' ' }],
        ['description', { description: 'a'.repeat(501) }],
        ['role', { role: 'a'.repeat(20_001) }],
        ['maxToolCalls', { maxToolCalls: '5' }],
        ['maxToolCalls', { maxToolCalls: '7.5' }],
        ['tools', { tools: [] }],
        ['subagents', { subagents: 'mine' }],
        ['subagents', { subagents: 'recon, recon' }],
        ['subagents', { subagents: 'Not A Key!' }],
    ])('refuses a wrong %s: %o', (field, overrides) => {
        expect(refused(overrides)).toEqual([field]);
    });
});

describe('toAgentProfileInput', () => {
    it('sends no maximum for an empty field and the sub-agents as a list', () => {
        expect(toAgentProfileInput(values({ subagents: 'recon,  coder' }))).toMatchObject({
            maxToolCalls: null,
            subagents: ['recon', 'coder'],
        });
        expect(toAgentProfileInput(values({ maxToolCalls: '12' })).maxToolCalls).toBe(12);
    });
});

const profileDraft = (overrides: Partial<AgentProfileDraft>): AgentProfileDraft => ({
    description: 'd',
    key: 'mine',
    maxToolCalls: null,
    model: AgentProfileModel.Coder,
    role: 'r',
    subagents: [],
    title: 'Mine',
    tools: ['file'],
    ...overrides,
});

describe('copyOf', () => {
    it('gives the copy a key and title of its own within the limits', () => {
        const draft = profileDraft({ key: `${'a'.repeat(54)}-bcdef`, title: 'T'.repeat(100) });
        const copy = copyOf(draft);

        expect(copy.key).toBe(`${'a'.repeat(54)}-copy`);
        expect(copy.title).toBe(`${'T'.repeat(93)} (copy)`);
        expect(refused(toFormValues(copy))).toEqual([]);
    });
});
