import { describe, expect, it } from 'vitest';

import { engagement } from '@/test-utils/attack-chain';

import { credentialRows, openPorts, weaknessRows } from './tables';

describe('openPorts', () => {
    it('lists the ports not reported closed by host and number, with their services', () => {
        const graph = engagement();

        graph.nodes.find(({ id }) => id === 'web')!.properties.state = 'filtered';

        expect(openPorts(graph)).toEqual([
            {
                host: '10.0.0.5',
                id: 'ssh',
                port: 22,
                protocol: 'tcp',
                service: 'ssh',
                version: 'OpenSSH 9.6',
            },
        ]);
        expect(openPorts(engagement()).map(({ port }) => port)).toEqual([22, 80]);
    });
});

describe('weaknessRows', () => {
    it('lists weaknesses worst first with their place, without false positives', () => {
        expect(weaknessRows(engagement())).toEqual([
            {
                cve: 'CVE-2026-1',
                id: 'sqli',
                kind: 'vulnerability',
                name: 'SQL injection',
                on: ['10.0.0.5:80'],
                severity: 'high',
                status: '',
            },
        ]);
    });
});

describe('credentialRows', () => {
    it('tells whether a credential was confirmed and what it gave', () => {
        const graph = engagement();

        expect(credentialRows(graph)).toEqual([
            {
                access: ['web on 10.0.0.5'],
                account: 'web',
                confirmed: 'Yes',
                host: '10.0.0.5',
                id: 'password',
                source: 'users table',
                type: 'password',
            },
        ]);

        const password = graph.nodes.find(({ id }) => id === 'password')!;

        password.properties.confirmed = 'false';
        expect(credentialRows(graph)[0]!.confirmed).toBe('No');
        delete password.properties.confirmed;
        expect(credentialRows(graph)[0]!.confirmed).toBe('Not checked');
    });
});
