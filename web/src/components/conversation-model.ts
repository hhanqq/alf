import type {ConversationMessage} from '../api';

/** Polled and earlier pages update messages by id; the result is in server order. */
export function mergeMessages(current: ConversationMessage[], incoming: ConversationMessage[]) {
    const byId = new Map(current.map(message => [message.id, message]));
    for (const message of incoming) byId.set(message.id, message);
    return [...byId.values()].sort((a, b) => a.id - b.id);
}

export type Turn = { id: number; question: string; answer?: ConversationMessage };
/** A question with its answer; an answer whose question is on an earlier page waits for that page. */
export function toTurns(messages: ConversationMessage[]): Turn[] {
    const answers = new Map(messages.filter(message => message.author === 'assistant' && message.reply_to !== null).map(message => [message.reply_to!, message]));
    return messages.filter(message => message.author === 'user').map(message => ({ id: message.id, question: message.text, answer: answers.get(message.id) }));
}

/** Older answers sometimes suggested the assistant's own request for competitor names. */
export function followupQuestions(questions: string[], general: boolean): string[] {
    const asUserQuestion = (text: string) =>
        general && /^(?:пожалуйста,?\s+)?(?:назовите|укажите|перечислите)\s/iu.test(text.trim())
        && /конкурент[а-яё]*/iu.test(text)
        && /(?:^|[\s,])я\s+(?:соберу|проверю|найду|подберу)\s+[^.!?]*(?:событи|новост|публикаци)/iu.test(text)
            ? 'Хочу указать конкурентов для поиска событий'
            : text;

    return [...new Set(questions.map(asUserQuestion))].slice(0, 3);
}
