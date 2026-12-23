import type { ReactNode } from 'react';

import { BarChart2 } from 'lucide-react';
import { ResponsiveContainer } from 'recharts';

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Spinner } from '@/components/ui/spinner';
import { t } from '@/lib/i18n';

import { DashboardError } from './dashboard-error';

export function ChartCard({
    children,
    className,
    description,
    empty,
    error,
    height = 300,
    legend,
    loading,
    title,
}: {
    children: ReactNode;
    className?: string;
    description?: ReactNode;
    empty?: boolean;
    error?: boolean;
    height?: number;
    legend?: { color: string; label: string }[];
    loading?: boolean;
    title: ReactNode;
}) {
    return (
        <Card className={className}>
            <CardHeader>
                <CardTitle>{title}</CardTitle>
                {description && <CardDescription>{description}</CardDescription>}
                {legend && !loading && !error && !empty && (
                    <ul className="text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 pt-1 text-xs">
                        {legend.map(({ color, label }) => (
                            <li
                                className="flex items-center gap-1.5"
                                key={label}
                            >
                                <span
                                    aria-hidden="true"
                                    className="size-2.5 rounded-xs"
                                    style={{ backgroundColor: color }}
                                />
                                {label}
                            </li>
                        ))}
                    </ul>
                )}
            </CardHeader>
            <CardContent>
                {loading ? (
                    <div
                        className="flex items-center justify-center"
                        style={{ height }}
                    >
                        <Spinner
                            className="text-muted-foreground size-6"
                            variant="circle"
                        />
                    </div>
                ) : error ? (
                    <DashboardError
                        iconClassName="size-10"
                        style={{ height }}
                    />
                ) : empty ? (
                    <div
                        className="flex flex-col items-center justify-center gap-2"
                        style={{ height }}
                    >
                        <BarChart2 className="text-muted-foreground/30 size-10" />
                        <p className="text-muted-foreground text-sm">{t('No data for this period')}</p>
                    </div>
                ) : (
                    <ResponsiveContainer
                        height={height}
                        width="100%"
                    >
                        {children}
                    </ResponsiveContainer>
                )}
            </CardContent>
        </Card>
    );
}
