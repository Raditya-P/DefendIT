import type { McpServerFragmentFragment, PluginFragmentFragment } from '@/graphql/types';

import { McpTransport } from '@/graphql/types';

type McpTool = McpServerFragmentFragment['tools'][number];

export const mcpTool = (overrides: Partial<McpTool> = {}): McpTool => ({
    allowed: false,
    changed: false,
    description: 'Scans one host.',
    fingerprint: 'f-scan',
    inputSchema: '{"type":"object","properties":{"host":{"type":"string"}}}',
    name: 'scan',
    readOnly: false,
    title: '',
    ...overrides,
});

export const mcpServer = (overrides: Partial<McpServerFragmentFragment> = {}): McpServerFragmentFragment => ({
    checkedAt: '2026-09-22T10:00:00Z',
    createdAt: '2026-09-22T10:00:00Z',
    description: 'The proxy of the team.',
    enabled: true,
    error: '',
    headerNames: ['Authorization'],
    id: '5',
    name: 'burp',
    tools: [mcpTool()],
    transport: McpTransport.StreamableHttp,
    updatedAt: '2026-09-22T10:00:00Z',
    url: 'https://mcp.example.com/mcp',
    ...overrides,
});

export const plugin = (overrides: Partial<PluginFragmentFragment> = {}): PluginFragmentFragment => ({
    agentProfiles: [],
    author: 'Example Ltd',
    createdAt: '2026-09-22T10:00:00Z',
    description: 'Finds hosts and services.',
    enabled: true,
    homepage: '',
    id: '9',
    license: 'MIT',
    name: 'recon-kit',
    servers: [],
    skills: [
        {
            description: 'Scans a network.',
            files: ['scan.sh'],
            id: '21',
            instructions: 'Run **scan.sh** first.',
            name: 'scan',
        },
    ],
    title: 'Recon Kit',
    updatedAt: '2026-09-22T10:00:00Z',
    version: '1.2.0',
    warnings: [],
    ...overrides,
});
