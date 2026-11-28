import { useSyncExternalStore } from 'react';

const mobileQuery = '(max-width: 760px)';

function subscribe(notify: () => void) {
    const narrow = window.matchMedia(mobileQuery);
    narrow.addEventListener('change', notify);
    return () => narrow.removeEventListener('change', notify);
}

export function useMobileLayout() {
    return useSyncExternalStore(subscribe, () => window.matchMedia(mobileQuery).matches, () => false);
}
