import { expect, test } from '../../fixtures/test.ts';
import { entity } from '../../mocks/cassette.ts';
import { flowTabsCassette } from '../../mocks/cassettes/flows.ts';

const PATH = 'artifacts/scans/ports.txt';
const DOWNLOAD = 'GET /api/v1/flows/5/files/download';

const state = (skipped: object[]) => ({
    body: {
        data: {
            enabled: true,
            files: [{ path: PATH, saved_at: '2026-01-15T09:00:00Z' }],
            max_file_bytes: 1,
            max_files: 1,
            max_flow_bytes: 1,
            saved_at: '2026-01-15T09:00:00Z',
            skipped,
            skipped_more: 0,
        },
        status: 'success',
    },
});

test.describe('saved files', { tag: '@flows' }, () => {
    test.use({
        cassette: flowTabsCassette({
            queries: {
                flowFiles: [
                    {
                        data: {
                            flowFiles: [
                                entity('FlowFile', {
                                    flowId: '5',
                                    id: '9',
                                    isDir: false,
                                    modifiedAt: '2026-01-15T09:00:00Z',
                                    name: 'ports.txt',
                                    path: PATH,
                                    size: 11,
                                }),
                            ],
                        },
                        variables: { flowId: '5' },
                    },
                ],
            },
            rest: {
                [DOWNLOAD]: [{ body: '22/tcp open', contentType: 'application/octet-stream' }],
                'GET /api/v1/flows/5/artifacts': [state([])],
                'POST /api/v1/flows/5/artifacts/save': [
                    state([{ path: 'core.dump', reason: 'it is larger than the limit', size: 2048 }]),
                ],
            },
        }),
    });

    test('shows the saved files, saves on demand and says what was left out', async ({ page }) => {
        await page.goto('/flows/5');
        await page.getByRole('tab', { exact: true, name: 'Files' }).click();

        await expect(page.getByText('Saved from the sandbox')).toBeVisible();
        await page.getByRole('button', { name: 'Save files now' }).click();
        await page.getByRole('button', { name: '1 item was not saved' }).click();
        await expect(page.getByText('it is larger than the limit')).toBeVisible();
        await expect(page.getByRole('link', { name: 'Download all saved' })).toHaveAttribute('href', /=artifacts$/);

        await page.getByText('scans', { exact: true }).dblclick();
        await page.getByText('ports.txt').hover();
        await page.getByRole('button', { name: 'Row actions' }).last().click();
        await page.getByRole('menuitem', { name: 'View' }).click();

        await expect(page.getByRole('dialog').getByText('22/tcp open')).toBeVisible();
    });
});
