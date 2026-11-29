type Effect = 'risk' | 'opportunity';

// Reviewed excerpts for the saved analysis of Chinese truck shipments. Match the
// original claim so a new or differently qualified analysis keeps its own wording.
const reviewed = {
    risk: {
        original: 'Снижение октябрьского экспорта грузовиков на 22,5% к сентябрю может отражать охлаждение спроса на грузовую технику; если ваши клиенты — автопарки и дилеры, их закупочная активность по запчастям и узлам может снизиться вслед за спросом на саму технику.',
        value: 'Закупки запчастей могут снизиться.',
        note: 'Если ваши клиенты — автопарки и дилеры, а спрос на грузовики ослабевает.',
    },
    opportunity: {
        original: 'Накопленный рост поставок китайских грузовиков в Россию на 46,8% за январь–октябрь 2026 означает, что парк китайской техники на рынке растёт, а вместе с ним — спрос на узлы, детали и обслуживание; для оптовой торговли автозапчастями это расширяет базу клиентов, если вы работаете с сервисами и парками китайских грузовиков.',
        value: 'Рост поставок китайских грузовиков может повысить спрос на запчасти.',
        note: 'Если вы поставляете запчасти автопаркам и сервисам, которые работают с этой техникой.',
    },
};

export function overviewImpactCopy(effect: Effect, claim: string) {
    const excerpt = reviewed[effect];
    return claim.trim() === excerpt.original
        ? {value: excerpt.value, note: excerpt.note}
        : {value: claim};
}
