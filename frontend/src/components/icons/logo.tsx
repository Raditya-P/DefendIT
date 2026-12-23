import { useId } from 'react';

const RED = '#ce1126';
const SHIELD = 'M80 7 143 29V78C143 115 118 142 80 154 42 142 17 115 17 78V29Z';
// Two periods of 126 units, the distance `animate-logo-wave` moves, so its end meets its start.
const WAVE = 'M-109 0H143V72C120 52 100 54 80 72 60 90 40 92 17 72 -6 52 -26 54 -46 72 -66 90 -86 92 -109 72Z';

/** The DefendIT mark: a shield that carries a waving red over white. The outline lifts it off a red background. */
function Logo(props: React.SVGProps<SVGSVGElement>) {
    const clipId = useId();

    return (
        <svg
            fill="none"
            strokeLinejoin="round"
            viewBox="-4 -3.5 168 168"
            xmlns="http://www.w3.org/2000/svg"
            {...props}
        >
            <clipPath id={clipId}>
                <path d={SHIELD} />
            </clipPath>
            <path
                d={SHIELD}
                stroke="#fff"
                strokeWidth="19"
            />
            <path
                d={SHIELD}
                fill="#fff"
                stroke={RED}
                strokeWidth="9"
            />
            <g clipPath={`url(#${clipId})`}>
                <path
                    className="motion-safe:animate-logo-wave"
                    d={WAVE}
                    fill={RED}
                />
            </g>
        </svg>
    );
}

export default Logo;
