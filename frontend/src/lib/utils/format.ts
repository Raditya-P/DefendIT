import { format, isThisYear, isToday } from 'date-fns';

import { dateLocale, numberLocale, t } from '@/lib/i18n';

const PROVIDER_LABELS: Record<string, string> = {
    github: 'GitHub',
    google: 'Google',
};

export const formatAccountProvider = (provider?: string): null | string =>
    provider ? (PROVIDER_LABELS[provider] ?? provider) : null;

// Roles, statuses and message types whose name is not their identifier with capitals in every language.
const names: Record<string, string> = {
    advice: t('Advice'),
    answer: t('Answer'),
    ask: t('Ask'),
    created: t('Created'),
    done: t('Done'),
    failed: t('Failed'),
    finished: t('Finished'),
    input: t('Input'),
    report: t('Report'),
    retrieve: t('Retrieve'),
    running: t('Running'),
    search: t('Search'),
    store: t('Store'),
    subagent: t('Sub-agent'),
    thoughts: t('Thoughts'),
    waiting: t('Waiting'),
};

export const formatName = (name?: string): string =>
    names[name ?? ''] ??
    (name || '')
        .split('_')
        .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
        .join(' ');

export const formatDate = (date: Date) => {
    if (isToday(date)) {
        return format(date, 'HH:mm:ss');
    }

    if (isThisYear(date)) {
        return format(date, 'HH:mm, d MMM', { locale: dateLocale });
    }

    return format(date, 'HH:mm, d MMM yyyy', { locale: dateLocale });
};

export const formatTableDate = (date: Date) =>
    isThisYear(date) ? formatDate(date) : format(date, 'd MMM yyyy', { locale: dateLocale });

export const formatNumber = (value: number): string => new Intl.NumberFormat(numberLocale).format(value);

const fixed = (value: number, digits: number): string =>
    value.toLocaleString(numberLocale, {
        maximumFractionDigits: digits,
        minimumFractionDigits: digits,
        useGrouping: false,
    });

export const formatTokenCount = (count: number): string => {
    if (count >= 1_000_000_000) {
        return `${fixed(count / 1_000_000_000, 1)}B`;
    }

    if (count >= 1_000_000) {
        return `${fixed(count / 1_000_000, 1)}M`;
    }

    if (count >= 1_000) {
        return `${fixed(count / 1_000, 1)}K`;
    }

    return count.toString();
};

export const formatCost = (cost: number): string => {
    if (!cost) {
        return '$0';
    }

    if (cost >= 1) {
        return `$${fixed(cost, 2)}`;
    }

    if (cost >= 0.01) {
        return `$${fixed(cost, 3)}`;
    }

    return `$${fixed(cost, 4)}`;
};

export const formatDuration = (seconds: number): string => {
    if (seconds >= 3600) {
        const hours = Math.floor(seconds / 3600);
        const minutes = Math.floor((seconds % 3600) / 60);

        return `${hours}h ${minutes}m`;
    }

    if (seconds >= 60) {
        const minutes = Math.floor(seconds / 60);
        const remainingSeconds = Math.floor(seconds % 60);

        return `${minutes}m ${remainingSeconds}s`;
    }

    if (seconds >= 1) {
        return `${fixed(seconds, 1)}s`;
    }

    return `${(seconds * 1000).toFixed(0)}ms`;
};
