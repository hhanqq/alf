import { CSSProperties, useState } from 'react';
import { AlfaBankLogoMIcon } from '@alfalab/icons-logotype/AlfaBankLogoMIcon';
import catalog from './catalog-source-brands.json';
import './source-logo.css';

export type SourceLogoProps = {
    source: string;
    sourceId?: string;
    url?: string;
    size?: number;
    className?: string;
};

const KNOWN_BRANDS = {
    rbc: { name: 'РБК', file: 'rbc.png', domains: ['rbc.ru', 'rbk.ru'] },
    interfax: { name: 'Интерфакс', file: 'interfax.png', domains: ['interfax.ru', 'interfax-russia.ru'] },
    kommersant: { name: 'Коммерсантъ', file: 'kommersant.svg', domains: ['kommersant.ru'] },
    vedomosti: { name: 'Ведомости', file: 'vedomosti.png', domains: ['vedomosti.ru'] },
    tass: { name: 'ТАСС', file: 'tass.png', domains: ['tass.ru', 'tass.com'] },
    prime: { name: 'ПРАЙМ', file: 'prime.svg', domains: ['1prime.ru'] },
    finam: { name: 'Финам', file: 'finam.svg', domains: ['finam.ru'] },
    lenta: { name: 'Lenta.ru', file: 'lenta.png', domains: ['lenta.ru'] },
    cbr: { name: 'Банк России', file: 'cbr.svg', domains: ['cbr.ru'] },
    government: { name: 'Правительство России', file: 'government.svg', domains: ['government.ru'] },
    moex: { name: 'Московская биржа', file: 'moex.svg', domains: ['moex.com', 'moex.ru'] },
    'auto-components': { name: 'Автокомпоненты', file: 'auto-components.png', domains: ['a-kt.ru'] },
    road: { name: 'РОАД', file: 'road.png', domains: ['asroad.org'] },
    fishnews: { name: 'Fishnews', file: 'fishnews.png', domains: ['fishnews.ru'] },
    agroinvestor: { name: 'Агроинвестор', file: 'agroinvestor.png', domains: ['agroinvestor.ru'] },
    infranews: { name: 'InfraNews', file: 'infranews.png', domains: ['infranews.ru'] },
    oborot: { name: 'Оборот.ру', file: 'oborot.svg', domains: ['oborot.ru'] },
    mintrud: { name: 'Минтруд России', file: 'mintrud.png', domains: ['mintrud.gov.ru'] },
    garant: { name: 'ГАРАНТ.РУ', file: 'garant.svg', domains: ['garant.ru'] },
    buh: { name: 'БУХ.1С', file: 'buh.png', domains: ['buh.ru'] },
    'hr-portal': { name: 'HR-Portal', file: 'hr-portal.png', domains: ['hr-portal.ru'] },
    'procurement-gkgz': { name: 'Госзакупки.ру', file: 'gkgz.png', domains: ['gkgz.ru'] },
    energyland: { name: 'Energyland', file: 'energyland.png', domains: ['energyland.info'] },
    autostat: { name: 'Автостат', file: 'autostat.svg', domains: ['autostat.ru'] },
    'rambler-auto': { name: 'Рамблер Авто', file: 'rambler-auto.png', domains: ['auto.rambler.ru'] },
    abreview: { name: 'АвтоБизнесРевю', file: 'abreview.png', domains: ['abreview.ru'] },
    gruzovoy: { name: 'Грузовики', file: 'gruzovoy.png', domains: ['gruzovoy.ru'] },
    retailer: { name: 'Retailer', file: 'retailer.png', domains: ['retailer.ru'] },
    agroexpert: { name: 'Агроэксперт', file: 'agroexpert.png', domains: ['agroexpert.press'] },
    foodretail: { name: 'Foodretail', file: 'foodretail.png', domains: ['foodretail.ru'] },
    meatinfo: { name: 'Meatinfo', file: 'meatinfo.png', domains: ['meatinfo.ru'] },
    milknet: { name: 'Milknet', file: 'milknet.png', domains: ['milknet.biz'] },
    asninfo: { name: 'АСН-инфо', file: 'asninfo.png', domains: ['asninfo.ru'] },
    nopriz: { name: 'НОПРИЗ', file: 'nopriz.png', domains: ['nopriz.ru'] },
    klerk: { name: 'Клерк', file: 'klerk.png', domains: ['klerk.ru'] },
    'new-retail': { name: 'New Retail', file: 'new-retail.png', domains: ['new-retail.ru'] },
    sostav: { name: 'Sostav', file: 'sostav.png', domains: ['sostav.ru'] },
    tks: { name: 'TKS', file: 'tks.png', domains: ['tks.ru'] },
    alfabank: { name: 'Альфа-Банк', file: null, domains: ['alfabank.ru', 'alfa-bank.ru', 'alfabank.com'] },
} as const;

type BrandDefinition = { name: string; file: string | null; domains: readonly string[]; pathPrefixes?: readonly string[] };
const BRANDS: Readonly<Record<string, BrandDefinition>> = { ...KNOWN_BRANDS, ...catalog.brands };
const SOURCE_ALIASES: Readonly<Record<string, string>> = catalog.sourceAliases;

type BrandKey = keyof typeof BRANDS;

/** Resolve publisher identity, not a topic icon. Synthetic material always wins over a URL. */
export function getSourceBrand({ source, sourceId, url }: Pick<SourceLogoProps, 'source' | 'sourceId' | 'url'>) {
    const id = sourceId?.toLowerCase() ?? '';
    const name = source.trim().toLowerCase();
    if (id === 'demo' || /^демо(?:$|[-\s—])/iu.test(name) || name.includes('синтетическ') || url?.startsWith('demo:')) {
        return { key: 'demo', name: 'Публикация', file: null };
    }
    if (id === 'manual' || id.startsWith('manual:')) return {key:'manual',name:source.trim()||'Добавлено вами',file:null};
    const keys = Object.keys(BRANDS) as BrandKey[];
    const byId = id === 'alfa' || id.startsWith('alfa-') ? 'alfabank' : SOURCE_ALIASES[id] ?? keys.find((key) => id === key || id.startsWith(`${key}-`));
    let hostname = '';
    let pathname = '';
    try { const parsed = url ? new URL(url) : null; hostname = parsed?.hostname.toLowerCase() ?? ''; pathname = parsed?.pathname ?? ''; } catch { /* Non-web references have no publisher domain. */ }
    const byDomain = keys.find((key) => {
        const brand = BRANDS[key];
        return brand.domains.some((domain) => hostname === domain || hostname.endsWith(`.${domain}`))
            && (!brand.pathPrefixes || brand.pathPrefixes.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`)));
    });
    const byName = keys.find((key) => {
        const brandName = BRANDS[key].name.toLowerCase();
        return name === brandName || name.startsWith(`${brandName}.`) || name.startsWith(`${brandName} `);
    });
    const key = byId ?? byDomain ?? byName;
    return key ? { key, ...BRANDS[key] } : { key: 'unknown', name: source.trim() || 'Источник', file: null };
}

/** Keep the original publisher label unless its identity is unavailable. */
export function displaySourceName(source: Pick<SourceLogoProps, 'source' | 'sourceId' | 'url'>) {
    return getSourceBrand(source).key === 'demo' ? 'Публикация' : source.source.trim() || 'Источник';
}

/** Local publisher assets; a missing logo falls back to initials, with no third-party request. */
export function SourceLogo({ source, sourceId, url, size = 40, className = '' }: SourceLogoProps) {
    const brand = getSourceBrand({ source, sourceId, url });
    const [failedFile, setFailedFile] = useState<string | null>(null);
    const file = brand.file && brand.file !== failedFile ? `/assets/sources/${brand.file}` : null;
    const initials = brand.name.replace(/[^\p{L}\p{N}\s]/gu, '').split(/\s+/).slice(0, 2).map((part) => part[0]).join('').toUpperCase();
    return (
        <span className={`source-logo source-logo--${brand.key} ${className}`.trim()}
            style={{ '--source-logo-size': `${size}px` } as CSSProperties}
            role='img' aria-label={brand.name} title={brand.name}>
            {brand.key === 'alfabank' ? <AlfaBankLogoMIcon aria-hidden='true' />
                : brand.key === 'demo' ? <svg viewBox='0 0 24 24' width='65%' height='65%' fill='none' stroke='currentColor' strokeWidth='1.5' strokeLinecap='round' strokeLinejoin='round' aria-hidden='true' focusable='false'><path d='M14 3H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8l-5-5Z'/><path d='M14 3v5h5M9 12h6m-6 4h6'/></svg>
                : file ? <img src={file} alt='' width={size} height={size} decoding='async' onError={() => setFailedFile(brand.file)} />
                : <span className='source-logo__fallback' aria-hidden='true'>{initials || '?'}</span>}
        </span>
    );
}
