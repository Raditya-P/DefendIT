import type { AttackNodeKind } from '@/graphql/types';

import type { ChainEdge, ChainNode, Graph } from './chain';

import { severityOf } from './chain';
import { incomingOf, outgoingOf } from './views';

/** Equal siblings are folded from this many on. */
export const FOLD_AT = 8;

export interface Card {
    /** The group this card stands for, or the group an opened member came from. */
    group?: string;
    id: string;
    /** Set for a folded group: its members, without what hangs below them. */
    members?: ChainNode[];
    /** The node the card shows, or for a group the first of its members. */
    node: ChainNode;
}

export interface Folded {
    /** The card that shows each node. */
    cardOf: Map<string, string>;
    cards: Card[];
    links: { id: string; kind: ChainEdge['kind']; source: string; target: string }[];
}

const notable = new Set<string>([
    'access',
    'account',
    'credential',
    'misconfiguration',
    'privilege_change',
    'vulnerability',
] satisfies `${AttackNodeKind}`[]);

/** The nodes from which something notable is still to be reached. */
const leadingSomewhere = (graph: Graph, incoming: Map<string, ChainEdge[]>): Set<string> => {
    const queue = graph.nodes.filter((node) => notable.has(node.kind)).map(({ id }) => id);
    const leading = new Set<string>();

    for (let index = 0; index < queue.length; index++) {
        for (const edge of incoming.get(queue[index]!) ?? []) {
            if (!leading.has(edge.source)) {
                leading.add(edge.source);
                queue.push(edge.source);
            }
        }
    }

    return leading;
};

/**
 * Replaces each large set of equal siblings that lead nowhere further by one card, together with
 * everything that hangs only below them. Siblings are equal when they have the same kind, severity,
 * parents and kinds of relation below them.
 */
export const fold = (graph: Graph, opened: ReadonlySet<string>): Folded => {
    const incoming = incomingOf(graph.edges);
    const outgoing = outgoingOf(graph.edges);
    const leading = leadingSomewhere(graph, incoming);
    const siblings = new Map<string, ChainNode[]>();

    for (const node of graph.nodes) {
        if (leading.has(node.id)) {
            continue;
        }

        const parents = (incoming.get(node.id) ?? []).map(({ source }) => source).sort();
        const children = [...new Set((outgoing.get(node.id) ?? []).map(({ kind }) => kind))].sort();
        const key = `${node.kind}|${severityOf(node) ?? ''}|${parents.join(',')}|${children.join(',')}`;
        const list = siblings.get(key);

        if (list) {
            list.push(node);
        } else {
            siblings.set(key, [node]);
        }
    }

    const cardOf = new Map<string, string>();
    const groupCards: Card[] = [];
    const opening = new Map<string, string>();

    for (const [key, members] of siblings) {
        if (members.length < FOLD_AT) {
            continue;
        }

        if (opened.has(key)) {
            for (const member of members) {
                opening.set(member.id, key);
            }

            continue;
        }

        const id = `group:${key}`;

        groupCards.push({ group: key, id, members, node: members[0]! });

        const queue = members.map((member) => member.id);

        for (const memberId of queue) {
            cardOf.set(memberId, id);
        }

        for (let index = 0; index < queue.length; index++) {
            for (const { target } of outgoing.get(queue[index]!) ?? []) {
                const only = (incoming.get(target) ?? []).every(({ source }) => cardOf.get(source) === id);

                if (only && !cardOf.has(target) && !leading.has(target)) {
                    cardOf.set(target, id);
                    queue.push(target);
                }
            }
        }
    }

    const cards = [...groupCards];

    for (const node of graph.nodes) {
        if (!cardOf.has(node.id)) {
            cardOf.set(node.id, node.id);
            cards.push({ group: opening.get(node.id), id: node.id, node });
        }
    }

    const links = new Map<string, Folded['links'][number]>();

    for (const edge of graph.edges) {
        const source = cardOf.get(edge.source)!;
        const target = cardOf.get(edge.target)!;
        const id = `${source}>${target}>${edge.kind}`;

        if (source !== target) {
            links.set(id, { id, kind: edge.kind, source, target });
        }
    }

    return { cardOf, cards, links: [...links.values()] };
};
