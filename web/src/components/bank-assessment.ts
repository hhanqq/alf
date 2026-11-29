// Exact notices emitted by the ML service and the legacy demo generator.
const emptyBankNotices = new Set([
    'В доступных материалах банка нет оценки этого события',
    'В материалах Альфа-Банка нет данных по теме события: разбор основан только на внешних источниках',
    'В этом разборе нет оценки Альфа-Банка по событию',
]);

export function isEmptyBankNotice(text: string) {
    return emptyBankNotices.has(text.trim().replace(/\.$/, ''));
}
