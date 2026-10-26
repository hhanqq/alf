import {bankResearchExcerpt} from './bank-research';
import type {BankMaterialView} from '../api';
import type {BankWidgetMaterial} from './OverviewWidgets';
export const bankMaterialHref=(id:string)=>`#/bank-material/${encodeURIComponent(id)}`;
export function bankMaterialWidget(value?:BankMaterialView|null):BankWidgetMaterial|undefined {
 const material=value?.material;if(!material)return undefined;
 const ocr=material.fragments.filter(fragment=>fragment.origin==='ocr');
 const exact=bankResearchExcerpt(ocr.map(fragment=>fragment.text));
 const digest=exact?undefined:bankResearchExcerpt(material.fragments.filter(fragment=>fragment.origin==='digest').map(fragment=>fragment.text));
 return {id:material.id,title:material.title,date:new Date(material.published_on).toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric',timeZone:'UTC'}),dateISO:material.published_on,stale:material.stale,excerpt:exact??digest,excerptOrigin:exact?'ocr':digest?'digest':undefined,fragments:material.fragments.map(fragment=>fragment.text),fragmentDetails:material.fragments,selectionReasons:material.selection_reasons,discussionHref:bankMaterialHref(material.id)};
}
export function validateBankMaterialContext(value:BankMaterialView,company:string,role:string):BankMaterialView {
 if(value.company_id!==company||value.user_role!==role)throw new Error('Контекст материала изменился. Обновите подборку.');
 if(value.material&&(!value.material.id||!value.material.title||!/^\d{4}-\d{2}-\d{2}$/.test(value.material.published_on)||!Array.isArray(value.material.fragments)||value.material.fragments.some(fragment=>!/^chunk:\d+$/.test(fragment.ref)||!['ocr','digest'].includes(fragment.origin)||typeof fragment.text!=='string')))throw new Error('Не удалось прочитать материал банка.');
 return value;
}
