import {Button} from '@alfalab/core-components/button';
import {modeRequirementText, type ModeContext} from '../runtime-mode';

export function ModeRequirement({me,onSwitch}:{me:ModeContext;onSwitch:()=>void}) {
    return <div className='assistant-mode-requirement' role='status'><p>{modeRequirementText(me)}</p><Button view='text' size={40} onClick={onSwitch}>Переключить режим</Button></div>;
}
