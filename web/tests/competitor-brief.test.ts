import assert from 'node:assert/strict';
import test from 'node:test';
import type { FeedItem, CompanySignal } from '../src/api';
import { selectCompetitorBrief } from '../src/components/competitor-brief';

const overview = {from:'',to:'',companies:[
    {name:'Компания',since:'',publications:6,sources:2,latest:[],personal_news_ids:[21,22]},
    {name:'Поисковая фраза',since:'',publications:10,sources:3,latest:[],personal_news_ids:[]},
]};
const signal:CompanySignal = {risk:'Возможен рост затрат',conditions:['Если изменится ставка по договору'],checks:['Сверить цену продления']};
function event(id:number, companySignal?:CompanySignal):FeedItem {
    return {story_id:id+100,news_id:id,title:'Публикация '+id,source:'Источник',source_id:'src',url:'',published_at:'',
        score:1,summary:'',sources:1,factors:[],event_type:'',relevance:{score:0,matched:[],components:{},reasons:[]},insight_id:null,company_signal:companySignal};
}
test('подтверждённое последствие выше событий без оценки и совпадения только с фразой',()=>{
    const brief = selectCompetitorBrief(overview,[event(30,signal),event(21),event(22,signal)]);
    assert.equal(brief?.storyId,122);
    assert.equal(brief?.risk,signal.risk);
    assert.equal(brief?.company,'Компания');
    assert.equal(brief?.condition,signal.conditions?.[0]);
    assert.equal(brief?.action,signal.checks?.[0]);
});
test('неизвестное условие сохраняется даже при старом полном разборе',()=>{
    const item=event(21,{checks:['Проверить ставку по договору']});
    item.insight_id=3;
    const brief=selectCompetitorBrief(overview,[item]);
    assert.equal(brief?.condition,'Проверить ставку по договору');
    assert.equal(brief?.risk,undefined);
});
test('новость вне подтверждённых совпадений не получает вывод из соседнего события',()=>{
    assert.equal(selectCompetitorBrief(overview,[event(20,signal)]),undefined);
});
