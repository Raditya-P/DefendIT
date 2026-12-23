import { Pause, Play, Radio } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Button } from '@/components/ui/button';
import { numberLocale, t } from '@/lib/i18n';

const TICK_MS = 500;
/** A replay takes at most this many ticks, however long the flow ran. */
const TICKS = 120;

interface TimelineBarProps {
    /** The moment on show, or null to follow the flow. */
    moment: null | number;
    moments: number[];
    onChange: (moment: null | number) => void;
}

export function TimelineBar({ moment, moments, onChange }: TimelineBarProps) {
    const [isPlaying, setIsPlaying] = useState(false);
    const last = moments.length - 1;
    const index =
        moment === null
            ? last
            : Math.max(
                  0,
                  moments.findLastIndex((other) => other <= moment),
              );

    useEffect(() => {
        if (!isPlaying) {
            return;
        }

        const timer = setTimeout(() => {
            const next = index + Math.max(1, Math.ceil(moments.length / TICKS));

            if (next >= last) {
                setIsPlaying(false);
                onChange(null);
            } else {
                onChange(moments[next]!);
            }
        }, TICK_MS);

        return () => clearTimeout(timer);
    }, [index, isPlaying, last, moments, onChange]);

    const shown = moments[index];
    const text = shown === undefined ? '' : new Date(shown).toLocaleString(numberLocale);

    return (
        <div
            aria-label={t('Timeline')}
            className="flex flex-wrap items-center gap-2"
            role="group"
        >
            <Button
                aria-label={isPlaying ? t('Pause the replay') : t('Play the replay')}
                disabled={last < 1}
                onClick={() => {
                    if (!isPlaying && moment === null) {
                        onChange(moments[0]!);
                    }

                    setIsPlaying(!isPlaying);
                }}
                size="icon-sm"
                variant="outline"
            >
                {isPlaying ? <Pause /> : <Play />}
            </Button>
            <input
                aria-label={t('Moment')}
                aria-valuetext={moment === null ? t('Live, {text}', { text }) : text}
                className="accent-primary h-6 min-w-32 flex-1"
                disabled={last < 1}
                max={Math.max(0, last)}
                min={0}
                onChange={(event) => {
                    const chosen = Number(event.target.value);

                    setIsPlaying(false);
                    onChange(chosen >= last ? null : moments[chosen]!);
                }}
                type="range"
                value={Math.max(0, index)}
            />
            <span className="text-muted-foreground text-xs tabular-nums">{text}</span>
            <Button
                aria-pressed={moment === null}
                onClick={() => {
                    setIsPlaying(false);
                    onChange(null);
                }}
                size="sm"
                variant={moment === null ? 'secondary' : 'outline'}
            >
                <Radio />
                {t('Live')}
            </Button>
        </div>
    );
}
