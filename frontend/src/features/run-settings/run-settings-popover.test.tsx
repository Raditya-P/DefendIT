import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { ContextPreset } from '@/graphql/types';

import type { RunSettingsValues } from './run-settings';

import { RunSettingsPopover } from './run-settings-popover';

const defaults = {
    concurrentSubagents: 3,
    contextPreset: ContextPreset.Balanced,
    subtasksPerTask: 15,
    timeBudgetSeconds: 10800,
    verifyResults: true,
};

const openPopover = async (values: RunSettingsValues) => {
    const user = userEvent.setup({ delay: null });
    const onChange = vi.fn();

    render(
        <RunSettingsPopover
            defaults={defaults}
            onChange={onChange}
            onRetry={vi.fn()}
            values={values}
        />,
    );
    await user.click(screen.getByRole('button', { name: 'Run settings' }));

    return { onChange, user };
};

describe('RunSettingsPopover', () => {
    it('shows the values of the installation and marks them as the default', async () => {
        await openPopover({});

        expect(screen.getByRole('spinbutton', { name: 'Time budget (minutes)' })).toHaveValue(180);
        expect(screen.getByRole('spinbutton', { name: 'Subtasks per task' })).toHaveValue(15);
        expect(screen.getByRole('combobox', { name: 'Context' })).toHaveTextContent('Balanced');
        expect(screen.getByRole('spinbutton', { name: 'Concurrent sub-agents' })).toHaveValue(3);
        expect(screen.getByRole('switch', { name: 'Check results' })).toBeChecked();
        expect(screen.getAllByText('Default')).toHaveLength(5);
    });

    it('hands over the changed values in seconds once it is closed', async () => {
        const { onChange, user } = await openPopover({ subtasksPerTask: 20 });

        const budget = screen.getByRole('spinbutton', { name: 'Time budget (minutes)' });
        await user.clear(budget);
        await user.type(budget, '30');
        expect(onChange).not.toHaveBeenCalled();
        await user.keyboard('{Escape}');

        expect(onChange).toHaveBeenCalledExactlyOnceWith({ subtasksPerTask: 20, timeBudgetSeconds: 1800 });
    });

    it('resets a value to the default of the installation', async () => {
        const { onChange, user } = await openPopover({ subtasksPerTask: 20 });

        await user.click(screen.getByRole('button', { name: 'Reset Subtasks per task to default' }));

        expect(screen.getByRole('spinbutton', { name: 'Subtasks per task' })).toHaveValue(15);
        await user.keyboard('{Escape}');
        expect(onChange).toHaveBeenCalledExactlyOnceWith({ subtasksPerTask: undefined });
    });

    it('turns the check of results off and back to the default', async () => {
        const { onChange, user } = await openPopover({});

        await user.click(screen.getByRole('switch', { name: 'Check results' }));
        await user.click(screen.getByRole('button', { name: 'Reset Check results to default' }));
        expect(screen.getByRole('switch', { name: 'Check results' })).toBeChecked();
        await user.click(screen.getByRole('switch', { name: 'Check results' }));
        await user.keyboard('{Escape}');

        expect(onChange).toHaveBeenCalledExactlyOnceWith({ verifyResults: false });
    });

    it('refuses a number outside the bounds and keeps the value it had', async () => {
        const { onChange, user } = await openPopover({});

        const subtasks = screen.getByRole('spinbutton', { name: 'Subtasks per task' });
        await user.clear(subtasks);
        await user.type(subtasks, '0');

        expect(subtasks).toHaveAttribute('aria-invalid', 'true');
        expect(screen.getByText('Enter a whole number from 1 to 50.')).toBeInTheDocument();
        await user.keyboard('{Escape}');
        expect(onChange).not.toHaveBeenCalled();
    });

    it('does not keep the first digits of a number it refuses', async () => {
        const { onChange, user } = await openPopover({ subtasksPerTask: 20 });

        const subtasks = screen.getByRole('spinbutton', { name: 'Subtasks per task' });
        await user.clear(subtasks);
        await user.type(subtasks, '55');
        await user.keyboard('{Escape}');

        expect(onChange).not.toHaveBeenCalled();
    });

    it('offers a retry when the settings cannot be loaded', async () => {
        const user = userEvent.setup({ delay: null });
        const onRetry = vi.fn();

        render(
            <RunSettingsPopover
                defaults={undefined}
                error={new Error('offline')}
                onChange={vi.fn()}
                onRetry={onRetry}
                values={undefined}
            />,
        );
        await user.click(screen.getByRole('button', { name: 'Run settings' }));
        await user.click(screen.getByRole('button', { name: 'Try again' }));

        expect(onRetry).toHaveBeenCalledOnce();
    });
});
