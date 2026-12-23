import type { ResultOf } from '@graphql-typed-document-node/core';

import type { AgentProfileFragmentFragment, AgentProfilesDocument } from '@/graphql/types';

import { AgentProfileModel, AgentProfileSource } from '@/graphql/types';

import type { Cassette } from '../cassette.ts';

import { entity, mergeCassettes } from '../cassette.ts';
import { baseQueries, baseRest } from './base.ts';

export const makeAgentProfile = (overrides: Partial<AgentProfileFragmentFragment> = {}): AgentProfileFragmentFragment =>
    entity('AgentProfile', {
        description: 'E2E tests the mainframe.',
        enabled: true,
        key: 'e2e-mainframe',
        maxToolCalls: 20,
        model: AgentProfileModel.Pentester,
        overridden: false,
        plugin: null,
        role: 'E2E **probe** the mainframe first.',
        source: AgentProfileSource.User,
        subagents: [],
        title: 'E2E Mainframe tester',
        tools: ['terminal', 'record_finding'],
        updatedAt: '2020-01-15T11:30:00Z',
        ...overrides,
    });

const agentProfiles: ResultOf<typeof AgentProfilesDocument> = {
    agentProfiles: [
        makeAgentProfile({
            key: 'universal',
            maxToolCalls: null,
            model: AgentProfileModel.PrimaryAgent,
            role: '',
            source: AgentProfileSource.BuiltIn,
            title: 'Universal agent',
            tools: ['advice', 'pentester'],
            updatedAt: null,
        }),
        makeAgentProfile(),
    ],
    agentProfileTools: [
        entity('AgentProfileTool', { description: 'Runs commands.', group: 'Sandbox', name: 'terminal' }),
        entity('AgentProfileTool', { description: 'Edits files.', group: 'Sandbox', name: 'file' }),
        entity('AgentProfileTool', { description: 'Records a weakness.', group: 'Findings', name: 'record_finding' }),
    ],
};

export const settingsAgentProfilesCassette = (override: Cassette = {}): Cassette =>
    mergeCassettes(
        { queries: { ...baseQueries(), agentProfiles: [{ data: agentProfiles }] }, rest: baseRest() },
        override,
    );
