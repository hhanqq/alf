/** Идентификатор клиентского запроса для идемпотентной отправки. */
export function newClientId(): string {
    const crypto = globalThis.crypto;
    // randomUUID exists only in secure contexts; the app may be opened over plain http on a LAN address.
    if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
    return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
}
