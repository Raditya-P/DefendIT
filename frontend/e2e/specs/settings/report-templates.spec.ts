import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { makeSection, makeTemplate, settingsReportsCassette } from '../../mocks/cassettes/reports.ts';
import { settingsPromptsCassette } from '../../mocks/cassettes/settings-prompts.ts';

const section = {
    block: null,
    body: '',
    id: 's0',
    prompt: 'Sum up the assessment.',
    sections: [],
    severity: null,
    shows: ['findings'],
    title: 'Summary',
    type: 'written',
    when: 'always',
    whenSeverity: null,
    words: 200,
};

const input = {
    accent: '',
    cover: '',
    description: 'The risk and the priorities in plain language.',
    footer: '',
    name: 'Copy of Executive summary',
    sections: [
        {
            ...section,
            body: 'Prepared for {{client}}.',
            id: '',
            prompt: '',
            shows: [],
            title: 'Legal notice',
            type: 'text',
            words: 0,
        },
        section,
    ],
};

const saved = makeTemplate({
    ...input,
    id: '20',
    sections: [
        makeSection({
            body: 'Prepared for {{client}}.',
            id: 's1',
            prompt: '',
            shows: [],
            title: 'Legal notice',
            type: makeSection().type,
            words: 0,
        }),
        makeSection(),
    ],
});

test.describe('report templates', { tag: '@settings' }, () => {
    test.use({
        cassette: settingsReportsCassette({
            mutations: {
                createReportTemplate: [{ data: { createReportTemplate: saved }, variables: { input } }],
            },
            queries: settingsPromptsCassette().queries,
        }),
    });

    test('a shipped template is copied, given a section and saved', async ({ page, pageErrorLog }) => {
        await page.goto('/settings/prompts');
        await page.locator('[data-sidebar="menu-button"]', { hasText: 'Report templates' }).click();
        await page.getByRole('button', { name: 'Copy Executive summary' }).click();
        await expect(page.getByRole('textbox', { name: 'Name' })).toHaveValue('Copy of Executive summary');

        await page.getByRole('button', { name: 'Add section' }).click();
        await page.getByRole('menuitem', { name: 'Fixed text' }).click();
        await page.getByRole('textbox', { name: 'Heading' }).fill('Legal notice');
        await page.getByRole('textbox', { name: 'Text' }).fill('Prepared for {{client}}.');
        await page.getByRole('button', { name: 'Move section 2 up: Legal notice' }).click();

        const outline = page.getByRole('region', { name: 'Outline of the report' });
        await expect(outline.getByRole('listitem').first()).toContainText('Legal notice');

        await page.getByRole('button', { name: 'Save template' }).click();

        await expect(page.getByText('Template saved')).toBeVisible();
        await expect(page).toHaveURL(/\/settings\/report-templates\/20$/);

        expectCleanPage(pageErrorLog);
    });
});
