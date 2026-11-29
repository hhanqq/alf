import {useEffect, useId, useRef, useState} from 'react';
import {IconButton} from '@alfalab/core-components/icon-button';
import {Popover} from '@alfalab/core-components/popover';
import {DotsHorizontalMIcon} from '@alfalab/icons-glyph/DotsHorizontalMIcon';
import type {FeedItem} from '../api';
import {feedItemSource, type FeedExclusion} from '../feed-visibility';

export function FeedItemMenu({item, onHide}: {item: FeedItem; onHide: (excluded: FeedExclusion) => void}) {
    const id = useId();
    const [anchor, setAnchor] = useState<HTMLButtonElement | null>(null);
    const [open, setOpen] = useState(false);
    const popup = useRef<HTMLDivElement>(null);
    const firstAction = useRef<HTMLButtonElement>(null);
    const source = feedItemSource(item);

    useEffect(() => {
        if (!open) return;
        function closeOnOutside(event: PointerEvent) {
            const target = event.target;
            if (target instanceof Node && !anchor?.contains(target) && !popup.current?.contains(target)) setOpen(false);
        }
        function closeOnEscape(event: KeyboardEvent) {
            if (event.key !== 'Escape') return;
            event.stopPropagation();
            setOpen(false);
            anchor?.focus();
        }
        document.addEventListener('pointerdown', closeOnOutside);
        document.addEventListener('keydown', closeOnEscape);
        return () => {
            document.removeEventListener('pointerdown', closeOnOutside);
            document.removeEventListener('keydown', closeOnEscape);
        };
    }, [anchor, open]);

    function hide(excluded: FeedExclusion) {
        setOpen(false);
        onHide(excluded);
    }

    return <>
        <IconButton ref={setAnchor} type="button" size={40} view="secondary" icon={DotsHorizontalMIcon}
            className="recent-event-more" aria-label={`Действия с новостью «${item.title}»`}
            aria-expanded={open} aria-controls={open ? id : undefined} onClick={() => setOpen(value => !value)}/>
        <Popover ref={popup} open={open} anchorElement={anchor} position="bottom-end"
            offset={[0, 6]} transitionDuration="120ms"
            transition={{timeout: 120, onEntered: () => firstAction.current?.focus({preventScroll: true})}}
            fallbackPlacements={['top-end', 'bottom-start']}>
            <div className="recent-event-menu" id={id} role="group" aria-label="Действия с новостью"
                onBlur={event => { if (event.relatedTarget !== anchor && !event.currentTarget.contains(event.relatedTarget)) setOpen(false); }}>
                <button ref={firstAction} type="button"
                    onClick={() => hide({kind: 'story', key: String(item.story_id), label: item.title})}>Убрать из ленты</button>
                {source && <button type="button" onClick={() => hide(source)}>Убрать источник из ленты</button>}
            </div>
        </Popover>
    </>;
}
