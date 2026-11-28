import { useEffect, useRef, useState, type UIEvent } from 'react';

export function useAssistantHeaderScroll(context: string | number | null | undefined) {
    const [compact, setCompact] = useState(false);
    const anchor = useRef<{ pane: HTMLElement; offset: number } | null>(null);

    useEffect(() => {
        anchor.current = null;
        setCompact(false);
    }, [context]);

    function trackHeaderScroll(event: UIEvent<HTMLElement>) {
        const pane = event.target;
        if (!(pane instanceof HTMLElement) || !pane.classList.contains('assistant-scroll')) return;

        const offset = Math.max(0, pane.scrollTop);
        const previous = anchor.current;
        if (!previous || previous.pane !== pane) {
            anchor.current = { pane, offset };
            return;
        }

        const distance = offset - previous.offset;
        if (Math.abs(distance) < 12) return;
        previous.offset = offset;
        setCompact(distance < 0);
    }

    return { compact, trackHeaderScroll };
}
