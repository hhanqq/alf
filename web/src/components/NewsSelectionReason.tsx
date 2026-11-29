import { useEffect, useId, useRef, useState } from 'react';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Popover } from '@alfalab/core-components/popover';
import { QuestionCircleLineMIcon } from '@alfalab/icons-glyph/QuestionCircleLineMIcon';
import type { Relevance } from '../api';
import { capitalize } from '../format';

export function selectionReason(relevance?: Relevance) {
    const candidates = [
        ...(relevance?.reasons ?? []),
        ...(relevance?.link_basis ?? []),
        ...(relevance?.matched ?? []).flatMap(factor => factor.reasons ?? []),
    ];
    const reason = candidates.map(text => text.trim()).find(text =>
        text && !/[:—]$/.test(text) && !/^изменение (?:действует|вступает в силу) /iu.test(text),
    );
    if (!reason) return null;

    const activity = /^(?:событие на рынке «[^»]+»: ваш вид деятельности —|событие касается вашей отрасли:|основной вид деятельности:)\s*(.+)$/iu.exec(reason)?.[1];
    const text = activity
        ? `Тема новости совпадает с вашим видом деятельности по ОКВЭД — ${activity}`
        : capitalize(reason);
    return /[.!?…]$/u.test(text) ? text : `${text}.`;
}

export function NewsSelectionReason({ reason, quotes }: { reason?: string; quotes?: {news: string; profile: string} }) {
    const id = useId();
    const [anchor, setAnchor] = useState<HTMLButtonElement | null>(null);
    const [open, setOpen] = useState(false);
    const popup = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!open) return;
        function closeOnOutside(event: PointerEvent) {
            const target = event.target;
            if (target instanceof Node && !anchor?.contains(target) && !popup.current?.contains(target)) setOpen(false);
        }
        function closeOnEscape(event: KeyboardEvent) {
            if (event.key !== 'Escape') return;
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

    if (!reason) return null;

    return <>
        <IconButton ref={setAnchor} size={32} view='secondary' icon={QuestionCircleLineMIcon} type='button'
            className='home-priority-reason-button' aria-label='Почему в вашей подборке' aria-expanded={open}
            aria-controls={open?id:undefined} onClick={()=>setOpen(value=>!value)}/>
        <Popover ref={popup} open={open} anchorElement={anchor} position='bottom-end'
            offset={[0,8]} withArrow withTransition={false} fallbackPlacements={['top-end','bottom-start']}>
            <div className='home-priority-reason-popup' id={id} role='region' aria-label='Почему в вашей подборке'>
                <strong>Почему в вашей подборке</strong>
                <p>{reason}</p>
                {quotes && <><p><strong>Из публикации</strong> «{quotes.news}»</p>
                    <p><strong>Из профиля</strong> «{quotes.profile}»</p></>}
            </div>
        </Popover>
    </>;
}
