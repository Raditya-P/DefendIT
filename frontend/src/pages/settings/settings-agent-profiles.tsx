import { Bot, Plus } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import type { AgentProfileDraft } from '@/features/agent-profiles/agent-profile-schema';
import type { AgentProfileFragmentFragment, AgentProfileInput } from '@/graphql/types';

import {
    AppHeader,
    AppHeaderAction,
    AppHeaderActions,
    AppHeaderContent,
    AppHeaderTitle,
} from '@/components/layouts/app/app-header';
import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { Input } from '@/components/ui/input';
import { AgentProfileCard } from '@/features/agent-profiles/agent-profile-card';
import { AgentProfileFormDialog } from '@/features/agent-profiles/agent-profile-form-dialog';
import { AgentProfileImportAction } from '@/features/agent-profiles/agent-profile-import-action';
import { copyOf } from '@/features/agent-profiles/agent-profile-schema';
import { useAgentProfiles } from '@/features/agent-profiles/use-agent-profiles';
import { AgentProfileSource } from '@/graphql/types';
import { t } from '@/lib/i18n';
import { matchesSearchTerm } from '@/lib/text-filter';

const sections = [
    { source: AgentProfileSource.User, title: t('Your profiles') },
    { source: AgentProfileSource.Plugin, title: t('From plugins') },
    { source: AgentProfileSource.BuiltIn, title: t('Built in') },
];

interface Editing {
    draft: AgentProfileDraft | null;
    /** The key of the profile that is changed; without one the dialog adds a profile. */
    key: null | string;
}

const saveFile = (name: string, content: string) => {
    const url = URL.createObjectURL(new Blob([content], { type: 'text/markdown' }));
    const link = document.createElement('a');

    link.href = url;
    link.download = name;
    link.click();
    URL.revokeObjectURL(url);
};

function SettingsAgentProfiles() {
    const {
        createProfile,
        deleteProfile,
        error,
        exportProfile,
        importProfile,
        profiles,
        refetch,
        setProfileEnabled,
        tools,
        updateProfile,
    } = useAgentProfiles();
    const [search, setSearch] = useState('');
    const [editing, setEditing] = useState<Editing | null>(null);
    const [deleting, setDeleting] = useState<AgentProfileFragmentFragment | null>(null);

    const term = search.trim();
    const found = profiles?.filter(
        ({ description, key, plugin, title }) =>
            !term || [title, key, description, plugin ?? ''].some((value) => matchesSearchTerm(value, term)),
    );

    const handleSave = (input: AgentProfileInput) =>
        editing?.key ? updateProfile(editing.key, input) : createProfile(input);

    const handleEnable = async ({ key, plugin }: AgentProfileFragmentFragment, enabled: boolean) => {
        const profile = await setProfileEnabled(key, enabled);

        if (enabled && plugin && !profile.enabled) {
            toast.info(t('Switch on the plugin {plugin} to use this profile', { plugin }));
        }
    };

    const handleDelete = async () => {
        if (!deleting) {
            return;
        }

        try {
            await deleteProfile(deleting.key);
            toast.success(t('Agent profile deleted'));
        } catch (deleteError) {
            toast.error(t('Failed to delete the agent profile'), { description: (deleteError as Error).message });
        }
    };

    return (
        <>
            <AppHeader>
                <AppHeaderContent>
                    <AppHeaderTitle icon={<Bot className="size-4 shrink-0" />}>{t('Agent profiles')}</AppHeaderTitle>
                </AppHeaderContent>
                <AppHeaderActions>
                    <AgentProfileImportAction onImport={importProfile} />
                    <AppHeaderAction
                        icon={<Plus />}
                        label={t('New profile')}
                        onClick={() => setEditing({ draft: null, key: null })}
                    />
                </AppHeaderActions>
            </AppHeader>
            <div className="mx-auto flex w-full max-w-3xl flex-col gap-4 p-4">
                {found ? (
                    <>
                        <p className="text-muted-foreground text-sm">
                            {t(
                                'The planner gives each subtask the profile that fits it best, out of those switched on here.',
                            )}
                        </p>
                        <Input
                            aria-label={t('Search agent profiles')}
                            onChange={(event) => setSearch(event.target.value)}
                            placeholder={t('Search')}
                            type="search"
                            value={search}
                        />
                        {found.length === 0 && (
                            <Empty>
                                <EmptyHeader>
                                    <EmptyMedia variant="icon">
                                        <Bot />
                                    </EmptyMedia>
                                    <EmptyTitle>{t('No profile matches')}</EmptyTitle>
                                    <EmptyDescription>{t('Try another word.')}</EmptyDescription>
                                </EmptyHeader>
                            </Empty>
                        )}
                        {sections.map(({ source, title }) => {
                            const listed = found.filter((profile) => profile.source === source);

                            return (
                                listed.length > 0 && (
                                    <section
                                        aria-label={title}
                                        className="flex flex-col gap-2"
                                        key={source}
                                    >
                                        <h2 className="text-sm font-semibold">{title}</h2>
                                        {listed.map((profile) => (
                                            <AgentProfileCard
                                                key={`${profile.plugin ?? ''}/${profile.key}`}
                                                onCopy={() => setEditing({ draft: copyOf(profile), key: null })}
                                                onDelete={() => setDeleting(profile)}
                                                onEdit={() => setEditing({ draft: profile, key: profile.key })}
                                                onEnable={(enabled) => handleEnable(profile, enabled)}
                                                onExport={async () =>
                                                    saveFile(
                                                        `${profile.key}.md`,
                                                        await exportProfile(profile.key, profile.plugin),
                                                    )
                                                }
                                                profile={profile}
                                            />
                                        ))}
                                    </section>
                                )
                            );
                        })}
                    </>
                ) : error ? (
                    <ErrorState
                        message={error.message}
                        onRetry={refetch}
                        title={t('Error loading agent profiles')}
                    />
                ) : (
                    <LoadingState title={t('Loading agent profiles...')} />
                )}
            </div>
            <AgentProfileFormDialog
                catalogue={tools ?? []}
                draft={editing?.draft ?? null}
                isExisting={!!editing?.key}
                isOpen={!!editing}
                onClose={() => setEditing(null)}
                onSave={handleSave}
            />
            <ConfirmationDialog
                confirmText={t('Delete')}
                handleConfirm={handleDelete}
                handleOpenChange={(isOpen) => !isOpen && setDeleting(null)}
                isOpen={!!deleting}
                itemName={deleting?.title}
                itemType={t('agent profile')}
            />
        </>
    );
}

export default SettingsAgentProfiles;
