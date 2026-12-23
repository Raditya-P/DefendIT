import type { ReactNode } from 'react';

import {
    ArrowLeft,
    Blocks,
    Bot,
    FileCog,
    FileText,
    Key,
    Palette,
    Plug,
    Puzzle,
    Settings as SettingsIcon,
    User,
} from 'lucide-react';
import { useState } from 'react';
import { NavLink, useLocation } from 'react-router-dom';

import { VersionPanel } from '@/components/shared/version-panel';
import {
    Sidebar,
    SidebarContent,
    SidebarFooter,
    SidebarGroup,
    SidebarGroupContent,
    SidebarHeader,
    SidebarMenu,
    SidebarMenuButton,
    SidebarMenuItem,
} from '@/components/ui/sidebar';
import { t } from '@/lib/i18n';
import { routes } from '@/lib/routes';
import { getSafeReturnUrl } from '@/lib/utils/auth';

interface MenuItem {
    icon?: ReactNode;
    id: string;
    path: string;
    title: string;
}

interface SettingsSidebarMenuItemProps {
    item: MenuItem;
}

const menuItems: readonly MenuItem[] = [
    {
        icon: <User className="size-4" />,
        id: 'account',
        path: routes.settings.account,
        title: t('Account'),
    },
    {
        icon: <Plug className="size-4" />,
        id: 'providers',
        path: routes.settings.providers,
        title: t('Providers'),
    },
    {
        icon: <FileText className="size-4" />,
        id: 'prompts',
        path: routes.settings.prompts,
        title: t('Prompts'),
    },
    {
        icon: <Bot className="size-4" />,
        id: 'agent-profiles',
        path: routes.settings.agentProfiles,
        title: t('Agent profiles'),
    },
    {
        icon: <Blocks className="size-4" />,
        id: 'mcp-servers',
        path: routes.settings.mcpServers,
        title: t('MCP servers'),
    },
    {
        icon: <Puzzle className="size-4" />,
        id: 'plugins',
        path: routes.settings.plugins,
        title: t('Plugins'),
    },
    {
        icon: <Palette className="size-4" />,
        id: 'reports',
        path: routes.settings.reports,
        title: t('Report branding'),
    },
    {
        icon: <FileCog className="size-4" />,
        id: 'report-templates',
        path: routes.settings.reportTemplates,
        title: t('Report templates'),
    },
    {
        icon: <Key className="size-4" />,
        id: 'api-tokens',
        path: routes.settings.apiTokens,
        title: t('API Tokens'),
    },
] as const;

export function SettingsSidebar() {
    const location = useLocation();
    const [returnUrl] = useState(() =>
        getSafeReturnUrl((location.state as null | { from?: string })?.from ?? null, routes.flows),
    );

    return (
        <Sidebar collapsible="icon">
            <SidebarHeader>
                <SidebarMenu>
                    <SidebarMenuItem>
                        <VersionPanel
                            icon={
                                <SettingsIcon
                                    className="size-8 group-data-[collapsible=icon]:size-6"
                                    strokeWidth={4 / 3}
                                />
                            }
                            title={t('Settings')}
                        />
                    </SidebarMenuItem>
                </SidebarMenu>
            </SidebarHeader>
            <SidebarContent>
                <SidebarGroup>
                    <SidebarGroupContent>
                        <SidebarMenu>
                            {menuItems.map((item) => (
                                <SettingsSidebarMenuItem
                                    item={item}
                                    key={item.id}
                                />
                            ))}
                        </SidebarMenu>
                    </SidebarGroupContent>
                </SidebarGroup>
            </SidebarContent>
            <SidebarFooter>
                <SidebarMenuButton asChild>
                    <NavLink to={returnUrl}>
                        <ArrowLeft />
                        {t('Back to App')}
                    </NavLink>
                </SidebarMenuButton>
            </SidebarFooter>
        </Sidebar>
    );
}

function SettingsSidebarMenuItem({ item }: SettingsSidebarMenuItemProps) {
    const location = useLocation();
    // `/settings/reports` must not stay lit on a path that only begins with it.
    const isActive = location.pathname === item.path || location.pathname.startsWith(`${item.path}/`);

    return (
        <SidebarMenuItem>
            <SidebarMenuButton
                asChild
                isActive={isActive}
            >
                <NavLink to={item.path}>
                    {item.icon}
                    {item.title}
                </NavLink>
            </SidebarMenuButton>
        </SidebarMenuItem>
    );
}
