import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { toast } from 'sonner';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ReportTemplateFragmentFragment } from '@/graphql/types';

import { SidebarProvider } from '@/components/ui/sidebar';
import { ReportSectionType, ReportTemplate } from '@/graphql/types';
import { reportSection, reportTemplate } from '@/test-utils/reports';

import SettingsReportTemplate from './settings-report-template';
import SettingsReportTemplates from './settings-report-templates';

const state = vi.hoisted(() => ({
    createTemplate: vi.fn(),
    deleteTemplate: vi.fn(),
    error: undefined as Error | undefined,
    exportTemplate: vi.fn(),
    importTemplate: vi.fn(),
    refetch: vi.fn(),
    templates: [] as ReportTemplateFragmentFragment[],
    updateTemplate: vi.fn(),
}));

vi.mock('@/features/report-templates/use-report-templates', () => ({ useReportTemplates: () => state }));
vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn() } }));

const shipped = reportTemplate({ id: '-3', name: 'Executive summary', template: ReportTemplate.Executive });

const setup = (path = '/settings/report-templates') => {
    const router = createMemoryRouter(
        [
            { element: <SettingsReportTemplates />, path: '/settings/report-templates' },
            { element: <SettingsReportTemplate />, path: '/settings/report-templates/:templateId' },
        ],
        { initialEntries: [path] },
    );
    const user = userEvent.setup({ applyAccept: false, delay: null, pointerEventsCheck: 0 });

    render(
        <SidebarProvider>
            <RouterProvider router={router} />
        </SidebarProvider>,
    );

    return { router, user };
};

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, { error: undefined, templates: [reportTemplate(), shipped] });
});

describe('SettingsReportTemplates', () => {
    it('lets only your own template be changed or deleted', () => {
        setup();

        expect(screen.getByRole('button', { name: 'Edit Board report' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Delete Board report' })).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Edit Executive summary' })).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Delete Executive summary' })).not.toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Copy Executive summary' })).toBeInTheDocument();
    });

    it('deletes a template once confirmed', async () => {
        const { user } = setup();

        await user.click(screen.getByRole('button', { name: 'Delete Board report' }));
        expect(state.deleteTemplate).not.toHaveBeenCalled();
        await user.click(screen.getByRole('button', { name: 'Delete' }));

        expect(state.deleteTemplate).toHaveBeenCalledExactlyOnceWith('12');
    });

    it('sends the text of an imported file and says why one was refused', async () => {
        state.importTemplate.mockRejectedValue(new Error('unsupported version'));
        const { user } = setup();

        await user.upload(screen.getByLabelText('Template file'), new File(['{"version":9}'], 't.json'));

        await waitFor(() =>
            expect(toast.error).toHaveBeenCalledWith('Template not imported', { description: 'unsupported version' }),
        );
        expect(state.importTemplate).toHaveBeenCalledExactlyOnceWith('{"version":9}');
    });
});

describe('SettingsReportTemplate', () => {
    it('starts a copy of a shipped template under a new name', async () => {
        state.createTemplate.mockImplementation(async (input) => reportTemplate({ ...input, id: '20' }));
        const { router, user } = setup('/settings/report-templates/-3');

        expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Copy of Executive summary');
        await user.click(screen.getByRole('button', { name: 'Save template' }));

        await waitFor(() => expect(router.state.location.pathname).toBe('/settings/report-templates/20'));
        expect(state.createTemplate).toHaveBeenCalledWith(
            expect.objectContaining({ name: 'Copy of Executive summary' }),
        );
    });

    it('opens a template whose ID the server sent as a number', () => {
        state.templates = [reportTemplate({ id: 12 as unknown as string })];
        setup('/settings/report-templates/12');

        expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Board report');
    });

    it('builds a new template section by section and saves it in that order', async () => {
        state.createTemplate.mockImplementation(async () => reportTemplate({ id: '20' }));
        const { user } = setup('/settings/report-templates/new');

        await user.type(screen.getByRole('textbox', { name: 'Name' }), 'Mine');

        for (const type of ['Written by the model', 'Fixed text']) {
            await user.click(screen.getByRole('button', { name: 'Add section' }));
            await user.click(screen.getByRole('menuitem', { name: type }));
        }

        const headings = screen.getAllByRole('textbox', { name: 'Heading' });
        await user.type(headings[0]!, 'First');
        await user.type(screen.getByRole('textbox', { name: 'Prompt' }), 'Sum up.');
        await user.type(headings[1]!, 'Second');
        await user.type(screen.getByRole('textbox', { name: 'Text' }), '{{{{company}}');
        await user.click(screen.getByRole('button', { name: 'Move section 2 up: Second' }));
        await user.click(screen.getByRole('button', { name: 'Save template' }));

        await waitFor(() => expect(state.createTemplate).toHaveBeenCalled());
        expect(state.createTemplate.mock.calls[0]![0].sections).toMatchObject([
            { body: '{{company}}', title: 'Second', type: ReportSectionType.Text },
            { prompt: 'Sum up.', title: 'First', type: ReportSectionType.Written },
        ]);
    });

    it('saves against the revision it read and offers to reload when that is stale', async () => {
        state.templates = [reportTemplate({ revision: 4 })];
        state.updateTemplate.mockRejectedValue(new Error('reload it before saving'));
        const { user } = setup('/settings/report-templates/12');

        await user.type(screen.getByRole('textbox', { name: 'Name' }), '!');
        await user.click(screen.getByRole('button', { name: 'Save template' }));

        await waitFor(() => expect(toast.error).toHaveBeenCalled());
        expect(state.updateTemplate).toHaveBeenCalledWith('12', 4, expect.objectContaining({ name: 'Board report!' }));
        expect(vi.mocked(toast.error).mock.calls[0]![1]).toMatchObject({ action: { label: 'Reload' } });
    });

    it('removes a section and refuses a template left without one', async () => {
        state.templates = [reportTemplate({ sections: [reportSection()] })];
        const { user } = setup('/settings/report-templates/12');

        await user.click(screen.getByRole('button', { name: 'Remove section 1: Summary' }));
        await user.click(screen.getByRole('button', { name: 'Save template' }));

        expect(await screen.findByRole('alert')).toHaveTextContent('Add at least one section');
        expect(state.updateTemplate).not.toHaveBeenCalled();
    });

    it('asks before leaving with unsaved changes', async () => {
        const { router, user } = setup('/settings/report-templates/12');

        await user.type(screen.getByRole('textbox', { name: 'Name' }), '!');
        void router.navigate('/settings/report-templates');

        expect(await screen.findByRole('dialog')).toHaveTextContent(/unsaved/i);
        expect(router.state.location.pathname).toBe('/settings/report-templates/12');
    });

    it('says that a template that is gone was not found', () => {
        setup('/settings/report-templates/99');

        expect(screen.getByText('Report template not found')).toBeInTheDocument();
    });
});
