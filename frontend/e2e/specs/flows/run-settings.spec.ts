import type { ResultOf } from '@graphql-typed-document-node/core';

import type { CreateFlowDocument, UpdateFlowRunSettingsDocument } from '@/graphql/types';

import { ContextPreset, StatusType } from '@/graphql/types';

import { expect, test } from '../../fixtures/test.ts';
import { scanA11y } from '../../helpers/a11y.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import {
    FLOW_A_INITIAL_IDS,
    flowQueryData,
    flowsCassette,
    makeFlow,
    makeMessage,
    PROVIDER,
} from '../../mocks/cassettes/flows.ts';
import { flowRunSettings, runSettingsDefaults } from '../../mocks/cassettes/run-settings.ts';

const CREATED_FLOW = makeFlow('7', 'Say Hello Flow', StatusType.Created);
const WAITING_FLOW = makeFlow('5', 'E2E Alpha', StatusType.Waiting);
const created: ResultOf<typeof CreateFlowDocument> = { createFlow: CREATED_FLOW };
const updated: ResultOf<typeof UpdateFlowRunSettingsDocument> = {
    updateFlowRunSettings: flowRunSettings('5', 4).flow,
};

test.describe('run settings of a new flow', { tag: '@flows' }, () => {
    test.use({
        cassette: flowsCassette({
            mutations: {
                createFlow: [
                    {
                        data: created,
                        setFlag: 'flow-created',
                        variables: {
                            input: 'Say hello',
                            modelProvider: PROVIDER.name,
                            runSettings: { contextPreset: ContextPreset.Compact, subtasksPerTask: 2 },
                        },
                    },
                ],
            },
            queries: {
                flow: [{ data: flowQueryData(CREATED_FLOW, []), variables: { id: '7' } }],
                providers: [{ data: { providers: [PROVIDER] } }],
                runSettingsDefaults: [{ data: runSettingsDefaults }],
            },
            subscriptions: {
                flowCreated: [
                    { frames: [{ payload: { data: { flowCreated: CREATED_FLOW } }, whenFlag: 'flow-created' }] },
                ],
            },
        }),
    });

    test('are chosen with the keyboard and sent with the flow', async ({ page, pageErrorLog }) => {
        await page.goto('/flows/new');
        await expect(page.getByText(PROVIDER.name)).toBeVisible();

        await page.getByRole('button', { name: 'Run settings' }).focus();
        await page.keyboard.press('Enter');

        const panel = page.getByRole('dialog', { name: 'Run settings' });

        await expect(panel.getByText('Default')).toHaveCount(5);
        await panel.getByRole('spinbutton', { name: 'Subtasks per task' }).fill('2');
        await panel.getByRole('combobox', { name: 'Context' }).click();
        await page.getByRole('option', { name: 'Compact' }).click();
        await expect(panel.getByText('Default')).toHaveCount(3);
        // The type tabs of the page name panels it does not render.
        await scanA11y(page, page.url(), [{ rule: 'aria-valid-attr-value', target: /-trigger-/ }]);
        await page.keyboard.press('Escape');

        await page.getByPlaceholder(/Describe what you would like DefendIT to test/).fill('Say hello');
        await page.getByRole('button', { name: 'Submit' }).click();

        await expect(page).toHaveURL(/\/flows\/7/);
        expectCleanPage(pageErrorLog);
    });
});

test.describe('run settings of a flow', { tag: '@flows' }, () => {
    test.use({
        cassette: flowsCassette({
            mutations: {
                updateFlowRunSettings: [
                    { data: updated, setFlag: 'saved', variables: { flowId: '5', input: { subtasksPerTask: 4 } } },
                ],
            },
            queries: {
                flow: [
                    {
                        data: flowQueryData(
                            WAITING_FLOW,
                            FLOW_A_INITIAL_IDS.map((id) => makeMessage(id, '5')),
                        ),
                        variables: { id: '5' },
                    },
                ],
                flowRunSettings: [
                    { data: flowRunSettings('5'), variables: { flowId: '5' } },
                    { data: flowRunSettings('5', 4), variables: { flowId: '5' }, whenFlag: 'saved' },
                ],
                runSettingsDefaults: [{ data: runSettingsDefaults }],
            },
        }),
    });

    test('are changed from the composer on a phone', async ({ page, pageErrorLog }) => {
        await page.setViewportSize({ height: 780, width: 390 });
        await page.goto('/flows/5?tab=automation');

        await page.getByRole('button', { name: 'Run settings' }).click();

        const panel = page.getByRole('dialog', { name: 'Run settings' });
        const subtasks = panel.getByRole('spinbutton', { name: 'Subtasks per task' });

        await expect(subtasks).toHaveValue('15');
        await expect(panel).toBeInViewport({ ratio: 1 });
        await subtasks.fill('4');

        const saved = page.waitForRequest(
            (request) =>
                request.method() === 'POST' && request.postDataJSON()?.operationName === 'updateFlowRunSettings',
        );

        await page.keyboard.press('Escape');
        await saved;

        await page.getByRole('button', { name: 'Run settings' }).click();
        await expect(subtasks).toHaveValue('4');
        await expect(panel.getByRole('button', { name: 'Reset Subtasks per task to default' })).toBeVisible();
        expectCleanPage(pageErrorLog);
    });
});
