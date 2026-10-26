import type {ConversationMessage} from '../api';

/** A stable id for one question: retries of the same text must not create a second question on the server. */
export function newClientId(): string {
    const crypto = globalThis.crypto;
    // randomUUID exists only in secure contexts; the app may be opened over plain http on a LAN address.
    if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
    return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
}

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
