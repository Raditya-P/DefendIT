import { useState } from 'react';
import { toast } from 'sonner';

import { t } from '@/lib/i18n';
import { Log } from '@/lib/log';

import type { RunSettingsValues } from './run-settings';

import { RunSettingsPopover } from './run-settings-popover';
import { useFlowRunSettings, useRunSettingsDefaults } from './use-run-settings';

export function FlowRunSettings({ disabled, flowId }: { disabled?: boolean; flowId: string }) {
    const [isOpen, setIsOpen] = useState(false);
    const installation = useRunSettingsDefaults(isOpen);
    const flow = useFlowRunSettings(flowId, isOpen);

    const save = async (values: RunSettingsValues) => {
        try {
            await flow.update(values);
        } catch (error) {
            toast.error(t('Failed to save the run settings'), {
                description: error instanceof Error ? error.message : undefined,
            });
            Log.error('Error updating run settings:', error);
        }
    };

    return (
        <RunSettingsPopover
            defaults={installation.defaults}
            disabled={disabled}
            error={flow.error ?? installation.error}
            isLoading={flow.isLoading || installation.isLoading}
            onChange={(values) => void save(values)}
            onOpenChange={setIsOpen}
            onRetry={() => {
                void flow.refetch();
                void installation.refetch();
            }}
            values={flow.values}
        />
    );
}
