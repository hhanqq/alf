import {useLayoutEffect, type RefObject} from 'react';

export function useAssistantViewport(shell: RefObject<HTMLDivElement>, active: boolean, mobile: boolean) {
    useLayoutEffect(() => {
        const element = shell.current;
        const viewport = window.visualViewport;
        if (!active || !element || !viewport) return;

        let restingHeight = viewport.height;
        let layoutWidth = window.innerWidth;
        let frame = 0;
        const update = () => {
            const focus = document.activeElement;
            const editing = focus instanceof HTMLElement && element.contains(focus) &&
                focus.matches('textarea:not(:disabled):not([readonly]), input:not(:disabled):not([readonly]):is([type=text],[type=search],:not([type])), [contenteditable=true]');
            if (!editing || window.innerWidth !== layoutWidth) {
                restingHeight = viewport.height;
                layoutWidth = window.innerWidth;
            }
            element.style.setProperty('--chat-viewport-height', `${viewport.height}px`);
            element.toggleAttribute('data-assistant-keyboard', mobile && editing && viewport.scale <= 1.05 &&
                Math.max(restingHeight, window.innerHeight) - viewport.height > 100);
        };
        const updateAfterFocus = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(update); };
        update();
        viewport.addEventListener('resize', update);
        window.addEventListener('resize', update);
        element.addEventListener('focusin', updateAfterFocus);
        element.addEventListener('focusout', updateAfterFocus);
        return () => {
            cancelAnimationFrame(frame);
            viewport.removeEventListener('resize', update);
            window.removeEventListener('resize', update);
            element.removeEventListener('focusin', updateAfterFocus);
            element.removeEventListener('focusout', updateAfterFocus);
            element.style.removeProperty('--chat-viewport-height');
            element.removeAttribute('data-assistant-keyboard');
        };
    }, [shell, active, mobile]);
}
