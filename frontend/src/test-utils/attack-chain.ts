import type { ChainEdge, ChainNode, Graph } from '@/features/attack-chain/chain';
import type { AttackChainQuery } from '@/graphql/types';

import { AttackEdgeKind, AttackNodeKind } from '@/graphql/types';

/** 10:00:00 UTC on 2026-03-05 plus the given seconds. */
export const at = (seconds: number): number => Date.UTC(2026, 2, 5, 10, 0, seconds);

export const chainNode = (
    id: string,
    kind: `${AttackNodeKind}`,
    label: string,
    properties: Record<string, string> = {},
    seconds = 0,
): ChainNode => ({
    firstSeen: at(seconds),
    history: [],
    id,
    key: label.toLowerCase(),
    kind: kind as AttackNodeKind,
    label,
    properties,
    updatedAt: at(seconds),
});

export const chainEdge = (source: string, kind: `${AttackEdgeKind}`, target: string, seconds = 0): ChainEdge => ({
    firstSeen: at(seconds),
    id: `${source}-${kind}-${target}`,
    kind: kind as AttackEdgeKind,
    source,
    target,
});

/**
 * A small engagement: a web port with an SQL injection that gave a password, the access it opened
 * and an escalation to root; beside it an SSH port that led nowhere, a false positive and a failed
 * attempt.
 */
export const engagement = (): Graph => ({
    edges: [
        chainEdge('host', 'has_port', 'web'),
        chainEdge('host', 'has_port', 'ssh'),
        chainEdge('ssh', 'runs_service', 'openssh'),
        chainEdge('web', 'has_vulnerability', 'sqli', 1),
        chainEdge('web', 'has_vulnerability', 'imagined', 1),
        chainEdge('sqli', 'exposes', 'password', 2),
        chainEdge('password', 'yields_access', 'user', 3),
        chainEdge('host', 'has_access', 'user', 3),
        chainEdge('user', 'escalates_from', 'sudo', 4),
        chainEdge('sudo', 'escalates_to', 'root', 4),
        chainEdge('host', 'has_access', 'root', 4),
        chainEdge('ssh', 'targeted_by', 'guessing', 5),
    ],
    nodes: [
        chainNode('host', 'host', '10.0.0.5'),
        chainNode('web', 'port', '80/tcp', { host: '10.0.0.5', port: '80', protocol: 'tcp', state: 'open' }),
        chainNode('ssh', 'port', '22/tcp', { host: '10.0.0.5', port: '22', protocol: 'tcp' }),
        chainNode('openssh', 'service', 'ssh', { product: 'OpenSSH', version: '9.6' }),
        chainNode('sqli', 'vulnerability', 'SQL injection', { cve: 'CVE-2026-1', severity: 'high' }, 1),
        chainNode('imagined', 'vulnerability', 'Imagined', { severity: 'critical', status: 'false_positive' }, 1),
        chainNode(
            'password',
            'credential',
            'password of web',
            { account: 'web', confirmed: 'true', credential_type: 'password', host: '10.0.0.5', source: 'users table' },
            2,
        ),
        chainNode('user', 'access', 'web on 10.0.0.5', { level: 'user' }, 3),
        chainNode('sudo', 'privilege_change', 'sudo rule', {}, 4),
        chainNode('root', 'access', 'root on 10.0.0.5', { level: 'root' }, 4),
        chainNode('guessing', 'attempt', 'password guessing', {}, 5),
    ],
});

/** The same graph as the server sends it. */
export const chainReply = (
    graph: Graph,
    state: { readError?: string; reading?: boolean } = {},
): AttackChainQuery['attackChain'] => ({
    edges: graph.edges.map((edge) => ({ ...edge, firstSeen: new Date(edge.firstSeen).toISOString() })),
    nodes: graph.nodes.map((node) => ({
        ...node,
        firstSeen: new Date(node.firstSeen).toISOString(),
        history: [],
        updatedAt: new Date(node.updatedAt).toISOString(),
    })),
    readError: '',
    reading: false,
    ...state,
});
