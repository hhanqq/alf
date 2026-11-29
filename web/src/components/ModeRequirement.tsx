import {Button} from '@alfalab/core-components/button';
import {modeRequirementText, type ModeContext} from '../runtime-mode';

export function ModeRequirement({me,onSwitch,mobileNotice,message}:{me:ModeContext;onSwitch:()=>void;mobileNotice?:boolean;message?:string}) {
    if(mobileNotice&&me?.mode==='saved') {
        const date=me.saved_at && Number.isFinite(Date.parse(me.saved_at))
            ? new Intl.DateTimeFormat('ru-RU',{dateStyle:'long',timeZone:'Europe/Moscow'}).format(new Date(me.saved_at)) : null;
        return <section className='assistant-mode-requirement assistant-mode-notice' aria-label='Режим готовых данных'>
            <strong>Готовые данные{date&&<> · <time dateTime={me.saved_at}>{date}</time></>}</strong>
            <p>{message ?? 'Здесь сохранённые материалы. Для свежих новостей и новых ответов включите живой сбор.'}</p>
            <Button view='text' size={40} onClick={onSwitch}>Перейти к живому сбору</Button>
        </section>;
    }
    return <div className='assistant-mode-requirement' role='status'><p>{modeRequirementText(me)}</p><Button view='text' size={40} onClick={onSwitch}>Переключить режим</Button></div>;
}
