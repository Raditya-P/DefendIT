import { useEffect, useRef } from 'react';

import { ScrollArea, ScrollBar } from '@/components/ui/scroll-area';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import FlowAttackChain from '@/features/attack-chain/flow-attack-chain';
import FlowBrowser from '@/features/browser/flow-browser';
import FlowAgents from '@/features/flows/agents/flow-agents';
import FlowDashboard from '@/features/flows/dashboard/flow-dashboard';
import FlowFiles from '@/features/flows/files/flow-files';
import FlowAssistantMessages from '@/features/flows/messages/flow-assistant-messages';
import FlowAutomationMessages from '@/features/flows/messages/flow-automation-messages';
import FlowScreenshots from '@/features/flows/screenshots/flow-screenshots';
import FlowTasks from '@/features/flows/tasks/flow-tasks';
import FlowTerminal from '@/features/flows/terminal/flow-terminal';
import FlowTools from '@/features/flows/tools/flow-tools';
import FlowVectorStores from '@/features/flows/vector-stores/flow-vector-stores';
import FlowFindings from '@/features/reports/flow-findings';
import FlowReports from '@/features/reports/flow-reports';
import FlowShell from '@/features/shell/flow-shell';
import { useBreakpoint } from '@/hooks/use-breakpoint';
import { t } from '@/lib/i18n';
import { useUser } from '@/providers/user-provider';

interface FlowTabsProps {
    activeTab: string;
    onTabChange: (tab: string) => void;
}

function FlowTabs({ activeTab, onTabChange }: FlowTabsProps) {
    const { isDesktop } = useBreakpoint();
    const { authInfo } = useUser();
    const canUseShell = !!authInfo?.privileges?.includes('terminals.shell');

    const listRef = useRef<HTMLDivElement>(null);

    // A tab opened by its address can lie beyond the edge of the bar.
    useEffect(() => {
        listRef.current
            ?.querySelector('[data-state="active"]')
            ?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }, [activeTab]);

    return (
        <Tabs
            className="flex size-full flex-col"
            onValueChange={onTabChange}
            value={activeTab}
        >
            <div className="max-w-full pr-4">
                <ScrollArea className="w-full pb-3">
                    <TabsList
                        className="flex w-fit"
                        ref={listRef}
                    >
                        {!isDesktop && <TabsTrigger value="automation">{t('Automation')}</TabsTrigger>}
                        {!isDesktop && <TabsTrigger value="assistant">{t('Assistant')}</TabsTrigger>}
                        {!isDesktop && <TabsTrigger value="dashboard">{t('Dashboard')}</TabsTrigger>}
                        <TabsTrigger value="terminal">{t('Terminal')}</TabsTrigger>
                        {canUseShell && <TabsTrigger value="shell">{t('Shell')}</TabsTrigger>}
                        <TabsTrigger value="browser">{t('Browser')}</TabsTrigger>
                        <TabsTrigger value="tasks">{t('Tasks')}</TabsTrigger>
                        <TabsTrigger value="findings">{t('Findings')}</TabsTrigger>
                        <TabsTrigger value="attackChain">{t('Attack chain')}</TabsTrigger>
                        <TabsTrigger value="reports">{t('Reports')}</TabsTrigger>
                        <TabsTrigger value="agents">{t('Agents')}</TabsTrigger>
                        <TabsTrigger value="tools">{t('Searches')}</TabsTrigger>
                        <TabsTrigger value="vectorStores">{t('Vector Store')}</TabsTrigger>
                        <TabsTrigger value="files">{t('Files')}</TabsTrigger>
                        <TabsTrigger value="screenshots">{t('Screenshots')}</TabsTrigger>
                    </TabsList>
                    <ScrollBar orientation="horizontal" />
                </ScrollArea>
            </div>

            {!isDesktop && (
                <TabsContent
                    className="mt-1 flex-1 overflow-auto"
                    value="automation"
                >
                    <FlowAutomationMessages className="pr-4" />
                </TabsContent>
            )}
            {!isDesktop && (
                <TabsContent
                    className="mt-1 flex-1 overflow-auto"
                    value="assistant"
                >
                    <FlowAssistantMessages className="pr-4" />
                </TabsContent>
            )}
            {!isDesktop && (
                <TabsContent
                    className="mt-1 flex-1 overflow-auto pr-4"
                    value="dashboard"
                >
                    <FlowDashboard />
                </TabsContent>
            )}

            <TabsContent
                className="mt-1 flex-1 overflow-auto"
                value="terminal"
            >
                <FlowTerminal />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="shell"
            >
                <FlowShell />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="browser"
            >
                <FlowBrowser />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="tasks"
            >
                <FlowTasks />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="findings"
            >
                <FlowFindings />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="attackChain"
            >
                <FlowAttackChain />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="reports"
            >
                <FlowReports />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="agents"
            >
                <FlowAgents />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="tools"
            >
                <FlowTools />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="vectorStores"
            >
                <FlowVectorStores />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="files"
            >
                <FlowFiles />
            </TabsContent>

            <TabsContent
                className="mt-1 flex-1 overflow-auto pr-4"
                value="screenshots"
            >
                <FlowScreenshots />
            </TabsContent>
        </Tabs>
    );
}

export default FlowTabs;
