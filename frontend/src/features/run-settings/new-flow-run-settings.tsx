import { useState } from 'react';

import type { RunSettingsValues } from './run-settings';

import { RunSettingsPopover } from './run-settings-popover';
import { useRunSettingsDefaults } from './use-run-settings';

export function NewFlowRunSettings({
    disabled,
    onChange,
    values,
}: {
    disabled?: boolean;
    onChange: (values: RunSettingsValues) => void;
    values: RunSettingsValues;
}) {
    const [isOpen, setIsOpen] = useState(false);
    const { defaults, error, isLoading, refetch } = useRunSettingsDefaults(isOpen);

    return (
        <RunSettingsPopover
            defaults={defaults}
            disabled={disabled}
            error={error}
            isLoading={isLoading}
            onChange={onChange}
            onOpenChange={setIsOpen}
            onRetry={() => void refetch()}
            values={values}
        />
    );
}
