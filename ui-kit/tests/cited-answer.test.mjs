import test from 'node:test';
import assert from 'node:assert/strict';
import {getAnswerSections,getCitedAnswerSegments,getCitedAnswerBlocks,getAnswerSourceOrder} from '../src/components/cited-answer-model.ts';
import {getResponseSourceDocuments} from '../src/components/source-documents.ts';
const words=segments=>segments.filter(part=>'text' in part).map(part=>part.text).join('');
const source=(ref,title,date='2026-10-23')=>({ref,kind:'news',title,date,url:'https://example.org/'+title});

test('block reveal preserves prose, whitespace and source order across paragraphs',()=>{
    const text='Первый абзац [news:1].\n\nВторой абзац с условиями [chunk:bank].\n \nТретий абзац [news:1].';
    const blocks=getCitedAnswerBlocks(text);
    assert.equal(blocks.length,3);
    assert.equal(words(blocks.flat()),words(getCitedAnswerSegments(text)));
    assert.deepEqual(blocks.flat().flatMap(part=>'refs' in part?part.refs:[]),getAnswerSourceOrder(text));
});
test('a long single paragraph reveals at sentence boundaries without cutting a source token',()=>{
    const first='Условия нужно проверить перед решением. '.repeat(9);
    const text=first+'Публикация подтверждает событие [news:event][chunk:bank]. Следующий вывод требует проверки.';
    const blocks=getCitedAnswerBlocks(text);
    assert.ok(blocks.length>1);
    assert.equal(words(blocks.flat()),words(getCitedAnswerSegments(text)));
    assert.deepEqual(blocks.flat().filter(part=>'refs' in part),[{refs:['news:event','chunk:bank']}]);
});
test('short and empty answers do not create an artificial reveal queue',()=>{
    assert.equal(getCitedAnswerBlocks('Короткий ответ.').length,1);
    assert.deepEqual(getCitedAnswerBlocks('  '),[]);
});

test('primary text is the generated answer, not a concatenation of audit claims',()=>{
    const text='Модель объяснила связь с компанией.\n\nУсловия нужно проверить [news:1].';
    const parts=getCitedAnswerSegments(text,[{text:'Этот другой текст нельзя вставлять в ответ.',kind:'fact',sources:['news:2']}]);
    assert.equal(words(parts),'Модель объяснила связь с компанией.\n\nУсловия нужно проверить .');
    assert.deepEqual(getAnswerSourceOrder(text),['news:1']);
});
test('repeated excerpts share a number and first mention determines numbering',()=>{
    const sources={'news:b':source('news:b','B'),'news:a':source('news:a','A'),'chunk:a':{...source('chunk:a','A'),page:2}};
    const order=getAnswerSourceOrder('Сначала [news:a], затем [news:b], ещё [chunk:a].');
    const docs=getResponseSourceDocuments(sources,order);
    assert.deepEqual(docs.map(doc=>doc.source.title),['A','B']);
    assert.deepEqual(docs[0].refs,['news:a','chunk:a']);
    assert.equal(docs[0].excerpts.length,2);
});
test('different document dates never collapse into one version',()=>{
    const sources={a:source('a','A','2026-09-01'),b:source('b','A','2026-10-01')};
    assert.equal(getResponseSourceDocuments(sources).length,2);
});
test('adjacent ref tokens form one citation group for document-level deduplication',()=>{
    const parts=getCitedAnswerSegments('Оценка [forecast:a][chunk:a].');
    const citations=parts.filter(part=>'refs' in part);
    assert.equal(citations.length,1);
    assert.deepEqual(citations[0].refs,['forecast:a','chunk:a']);
    assert.equal(words(parts),'Оценка .');
});
test('unknown refs are not given a document number',()=>{
    assert.deepEqual(getAnswerSourceOrder('Тезис [news:missing].'),['news:missing']);
    assert.deepEqual(getResponseSourceDocuments({},['news:missing']),[]);
});
test('spacing between source tokens does not duplicate the same document marker',()=>{
    const parts=getCitedAnswerSegments('Оценка [forecast:a] [chunk:a].');
    assert.equal(parts.filter(part=>'refs' in part).length,1);
    assert.equal(words(parts),'Оценка .');
});
test('legacy paraphrases do not receive guessed citations',()=>{
    const text='Модель сформулировала вывод своими словами.';
    const parts=getCitedAnswerSegments(text,[{text:'Другой, похожий по смыслу вывод.',kind:'model',sources:['news:1']}]);
    assert.equal(words(parts),text);
    assert.deepEqual(getAnswerSourceOrder(text,[{text:'Другой, похожий по смыслу вывод.',kind:'model',sources:['news:1']}]),[]);
});
test('legacy exact text is preserved and duplicate audit claims retain all refs',()=>{
    const text='Первое предложение. Второе предложение.';
    const claims=[{text:'Первое предложение.',kind:'fact',sources:['news:1']},{text:'Первое предложение.',kind:'fact',sources:['news:2']}];
    assert.equal(words(getCitedAnswerSegments(text,claims)),text);
    assert.deepEqual(getAnswerSourceOrder(text,claims),['news:1','news:2']);
});
test('empty answers and ordinary numeric brackets do not manufacture sources',()=>{
    assert.deepEqual(getCitedAnswerSegments(''),[{text:''}]);
    assert.equal(words(getCitedAnswerSegments('Число [2026], а не ссылка.')),'Число [2026], а не ссылка.');
});

test('saved verified chat keeps each claim and its references under the corresponding heading', () => {
    const claims = [
        {kind: 'fact', text: 'Опубликован новый срок.', sources: ['news:event']},
        {kind: 'model', text: 'Уточните дату поставки.', sources: ['news:event', 'feature:contract']},
        {kind: 'model', text: 'Проверьте график платежей.', sources: ['feature:contract']},
    ];
    const limitations = ['Доступен только анонс.'];
    const text = claims.map(claim => claim.text).join(' ') + '\n\n' + limitations[0];
    const sections = getAnswerSections(text, claims, limitations);
    assert.deepEqual(sections.map(s => s.heading), ['Что известно', 'Вывод помощника', 'Ограничения источников']);
    const paragraphs = sections.flatMap(s => s.paragraphs);
    assert.deepEqual(paragraphs.map(words), [...claims.map(c => c.text), ...limitations]);
    assert.deepEqual(paragraphs.flatMap(p => p.filter(s => s.refs).map(s => s.refs)), claims.map(c => c.sources));
});

test('free-form legacy prose retains its own wording, paragraphs and inline source order', () => {
    const claims = [{kind: 'alfa_analytics', text: 'Другое утверждение.', sources: ['chunk:bank']}];
    const text = 'Первый вывод [news:1].\n\nВторой вывод [news:1] [news:2].';
    const sections = getAnswerSections(text, claims, ['Отсутствующая в ответе оговорка.']);
    assert.deepEqual(sections.map(section => section.heading), ['Главное', 'Подробности']);
    const segments = sections.flatMap(s => s.paragraphs).flat();
    assert.equal(words(segments), words(getCitedAnswerSegments(text)));
    assert.deepEqual(segments.filter(s => s.refs).map(s => s.refs), [['news:1'], ['news:1', 'news:2']]);
    assert.equal(getAnswerSections('Какой период вас интересует?')[0].heading, undefined);
});

test('a period added to a checked statement stays ahead of its citation', () => {
    const claims = [{kind: 'fact', text: 'Срок опубликован', sources: ['news:1']}];
    assert.deepEqual(getAnswerSections('Срок опубликован.', claims)[0].paragraphs[0],
        [{text: 'Срок опубликован.'}, {refs: ['news:1']}]);
});
