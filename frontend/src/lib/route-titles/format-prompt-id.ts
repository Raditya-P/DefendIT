import { t } from '@/lib/i18n';

export const formatPromptId = (key: string): string => {
    if (!/^[a-z][a-zA-Z]*$/.test(key)) {
        return t('Prompt');
    }

    if (key === 'subagent') {
        return t('Sub-agent');
    }

    return key.replaceAll(/([A-Z])/g, ' $1').replace(/^./, (str) => str.toUpperCase());
};
