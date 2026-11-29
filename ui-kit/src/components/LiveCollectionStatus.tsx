import {ArrowsCwMIcon} from '@alfalab/icons-glyph/ArrowsCwMIcon';
import './live-collection-status.css';

export function LiveCollectionStatus() {
    return <div className='live-collection-status'>
        <ArrowsCwMIcon aria-hidden='true'/>
        <div>
            <strong>Живой сбор</strong>
            <p>Свежие публикации, поиск и разбор новостей.</p>
        </div>
    </div>;
}
