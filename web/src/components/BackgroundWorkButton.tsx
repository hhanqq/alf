import { Button } from '@alfalab/core-components/button';
import { PauseMIcon } from '@alfalab/icons-glyph/PauseMIcon';
import { PlayMIcon } from '@alfalab/icons-glyph/PlayMIcon';

interface Props {
    enabled: boolean | undefined;
    pending: boolean;
    onToggle: () => void;
}

export function BackgroundWorkButton({ enabled, pending, onToggle }: Props) {
    const action = enabled === undefined
        ? 'Проверяем состояние фоновой работы'
        : enabled ? 'Остановить фоновую работу' : 'Включить фоновую работу';
    const Icon = enabled ? PauseMIcon : PlayMIcon;
    return <Button
        className='bank-background-work'
        view='secondary'
        size={40}
        type='button'
        onClick={onToggle}
        aria-label={action}
        title={action}
        loading={pending}
        disabled={enabled === undefined || pending}
        leftAddons={<Icon aria-hidden='true' />}
    >
        <span className='bank-background-work-label'>{enabled ? 'Остановить фон' : 'Включить фон'}</span>
    </Button>;
}
