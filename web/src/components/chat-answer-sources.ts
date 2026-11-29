import {getCitedAnswerSegments, type CitedClaim} from './cited-answer-model';
import type {ResponseSource} from './source-documents';

const ftsRef = 'feature:fts_countries';
const commonWords = /^(?:через|недел|компа|прове|стоит|можно|нужн|како|каки|пожал|наш[аиу]|помог|хотим|сегод|сейчас|будет|делать)/u;
const normalize = (text: string) => text.toLocaleLowerCase('ru').replaceAll('ё', 'е');

export function prepareChatSources(question: string, sources: Record<string, ResponseSource>, answer: string, claims?: CitedClaim[]) {
    const displaySources = {...sources};
    const fts = sources[ftsRef];
    if (fts?.kind === 'feature') {
        displaySources[ftsRef] = {
            ...fts,
            title: 'Страны внешней торговли компании по данным ФТС',
            text: fts.text?.trim() ? `В профиле компании указано: ${fts.text.trim()}. Поле ФТС содержит только страну торговой связи.` : fts.text,
        };
    }

    const terms = [...new Set((normalize(question).match(/[а-яa-z0-9]+/gu) ?? [])
        .filter(word => word.length >= 3 && !commonWords.test(word))
        .map(word => word.slice(0, Math.min(5, word.length >= 4 ? word.length - 1 : word.length))))];
    const groups = getCitedAnswerSegments(answer, claims).flatMap(segment => 'refs' in segment ? [segment.refs] : []);
    const cited = new Set(groups.flat());
    const leading = new Set(groups[0]);
    // First citation breaks ties. Uncited attachments stay after the evidence used in the answer.
    const ranked = [...new Set([...cited, ...Object.keys(sources)])].filter(ref => sources[ref]).map(ref => {
        const source = displaySources[ref];
        const titleWords = normalize(source.title).split(/[^а-яa-z0-9]+/u);
        const excerptWords = normalize(sources[ref].text ?? '').split(/[^а-яa-z0-9]+/u);
        let titleMatches = 0, excerptMatches = 0;
        for (const term of terms) {
            if (titleWords.some(word => word.startsWith(term))) titleMatches++;
            else if (excerptWords.some(word => word.startsWith(term))) excerptMatches++;
        }
        return {ref, cited: Number(cited.has(ref)), titleMatches, leading: Number(leading.has(ref)), excerptMatches, derived: Number(ref.startsWith('feature:exposure.'))};
    });
    ranked.sort((a, b) => b.cited - a.cited || b.titleMatches - a.titleMatches || b.leading - a.leading || b.excerptMatches - a.excerptMatches || a.derived - b.derived);
    return {sources: displaySources, order: ranked.map(item => item.ref)};
}
