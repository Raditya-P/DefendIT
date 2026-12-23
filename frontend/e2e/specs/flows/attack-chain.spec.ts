import { ResultType } from '@/graphql/types';
import { chainEdge, chainNode, chainReply, engagement } from '@/test-utils/attack-chain';

import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { flowTabsCassette } from '../../mocks/cassettes/flows.ts';

const variables = { flowId: '5' };

/** The engagement once a scan found another host. */
const grown = () => {
    const graph = engagement();

    graph.nodes.push(
        chainNode('db', 'host', '10.0.0.9'),
        chainNode('pg', 'port', '5432/tcp', { host: '10.0.0.9', port: '5432', protocol: 'tcp' }),
    );
    graph.edges.push(chainEdge('db', 'has_port', 'pg'));

    return chainReply(graph);
};

const grownAfterTheFirstAnswer = [
    { data: { attackChain: chainReply(engagement()) }, setFlag: 'chain-served', variables },
    { data: { attackChain: grown() }, variables, whenFlag: 'chain-served' },
];

test.describe('the attack chain of a flow', { tag: '@flows' }, () => {
    test.describe('on the page', () => {
        test.use({ cassette: flowTabsCassette() });

        test('can be explored by graph, search and view', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=attackChain');
            const graph = page.getByRole('group', { name: /^Attack chain graph/ });

            await graph.locator('[data-card="vulnerability"]').click();
            const details = page.getByRole('region', { name: 'Node details' });

            await expect(details).toContainText('CVE-2026-1');
            await details.getByRole('button', { name: /exposes credential password of web/ }).click();
            await expect(details.getByRole('heading', { name: 'password of web' })).toBeVisible();

            await page.getByRole('searchbox', { name: 'Search the graph' }).fill('root');
            await page.keyboard.press('Enter');
            await expect(page.getByRole('status').filter({ hasText: '1 of 1' })).toBeVisible();

            await page.getByRole('combobox', { name: 'View' }).click();
            await page.getByRole('option', { name: 'Infrastructure' }).click();
            await expect(graph).toContainText('22/tcp');
            await expect(graph).not.toContainText('SQL injection');

            await page.getByRole('button', { name: 'Full screen' }).click();
            await expect(page.getByRole('button', { name: 'Leave full screen' })).toBeVisible();
            // The panel is half of the window until it takes all of it.
            await expect.poll(async () => (await graph.boundingBox())!.width).toBeGreaterThan(900);
            await page.keyboard.press('Escape');
            await expect(page.getByRole('button', { name: 'Full screen' })).toBeVisible();

            expectCleanPage(pageErrorLog);
        });
    });

    test.describe('while the flow works', () => {
        test.use({
            cassette: flowTabsCassette({
                queries: { attackChain: grownAfterTheFirstAnswer },
                subscriptions: {
                    attackChainChanged: [
                        {
                            frames: [
                                {
                                    delayMs: 500,
                                    payload: {
                                        data: {
                                            attackChainChanged: { changedAt: '2026-03-05T10:01:00Z', flowId: '5' },
                                        },
                                    },
                                },
                            ],
                            variables,
                        },
                    ],
                },
            }),
        });

        test('takes in what a signal announces', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=attackChain');

            await expect(page.getByRole('table', { name: 'Open ports' })).toContainText('5432/tcp');

            expectCleanPage(pageErrorLog);
        });
    });

    test.describe('for a flow that ran without it', () => {
        test.use({
            cassette: flowTabsCassette({
                mutations: {
                    readAttackChain: [{ data: { readAttackChain: ResultType.Success }, setFlag: 'read', variables }],
                },
                queries: {
                    attackChain: [
                        { data: { attackChain: { edges: [], nodes: [], readError: '', reading: false } }, variables },
                        { data: { attackChain: chainReply(engagement()) }, variables, whenFlag: 'read' },
                    ],
                },
            }),
        });

        test('reads the results on demand', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=attackChain');
            await page.getByRole('button', { name: 'Read the results so far' }).click();

            await expect(page.getByRole('table', { name: 'Credentials' })).toContainText('users table');

            expectCleanPage(pageErrorLog);
        });
    });
});
