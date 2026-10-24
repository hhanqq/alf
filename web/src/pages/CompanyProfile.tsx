import { Gap } from '@alfalab/core-components/gap';
import { ProgressBar } from '@alfalab/core-components/progress-bar';
import { Table } from '@alfalab/core-components/table';
import { Typography, Text } from '@alfalab/core-components/typography';

import { useSession } from '../App';
import { Counterparty } from '../api';
import { PageHeader } from '../components/Page';
import { capitalize, fmtNum, PRODUCT_TITLES } from '../format';

export function CompanyProfile() {
    const { me, profile } = useSession();
    const f = profile.features;

    return (
        <>
            <PageHeader
                title='Профиль компании'
                subtitle='По этим признакам сервис отбирает события и объясняет их влияние. Все данные взяты из обезличенной выгрузки банка: вид деятельности, продукты, внешняя торговля, платежи.'
            />
            <section className='hero hero-compact' aria-label='Компания'>
                <div>
                    <Text view='primary-medium' className='hero-muted' tag='div'>
                        {[me.company_id, f.region ?? me.region].filter(Boolean).join(', ')}
                    </Text>
                    <div className='hero-number'>
                        {f.revenue_rub > 0 ? fmtNum(f.revenue_rub / 1e9) : '—'}
                        <span> {f.revenue_rub > 0 ? 'млрд ₽ выручки' : 'выручка неизвестна'}</span>
                    </div>
                    <Text view='primary-medium' tag='div'>
                        {f.okved_name}
                    </Text>
                    <Text view='primary-small' className='hero-muted' tag='div'>
                        ОКВЭД {f.okved_code}, {f.okved_section_name}
                    </Text>
                    <Gap size={16} />
                    <div className='hero-chips'>
                        {f.products.length === 0 && <span className='hero-chip'>Продуктов банка нет</span>}
                        {f.products.map((p) => (
                            <span className='hero-chip' key={p}>
                                {PRODUCT_TITLES[p] ?? p}
                            </span>
                        ))}
                    </div>
                </div>
                <div className='hero-panel'>
                    <HeroFact title='Внешняя торговля по данным ФТС' value={f.fts_countries.length ? f.fts_countries.join(', ') : 'нет данных'} />
                    {f.assumed_currencies.length > 0 && (
                        <HeroFact
                            title='Предполагаемые валюты расчётов'
                            value={f.assumed_currencies.join(', ')}
                            note='Оценка по странам: валюты и направления торговли в данных кейса нет'
                        />
                    )}
                    <HeroFact
                        title='Группа компаний'
                        value={f.group_size > 1 ? `${f.group_size} компаний` : 'нет'}
                        note={`Связанных через физлиц: ${f.linked_companies}`}
                    />
                </div>
            </section>
            <Gap size={16} />
            <div className='grid-2'>
                <section className='card span-2'>
                    <Typography.Title tag='h2' view='xsmall' font='styrene'>
                        К чему чувствителен бизнес
                    </Typography.Title>
                    <Gap size={8} />
                    {profile.exposures.map((e) => (
                        <div key={e.factor} className='list-row' style={{ padding: 'var(--gap-12) 0' }}>
                            <div className='factor-row'>
                                <Text view='primary-medium' weight='medium'>
                                    {capitalize(e.title)}
                                </Text>
                                <ProgressBar value={Math.round(e.weight * 100)} view='accent' size={4} />
                                <Text view='primary-small' color='secondary'>
                                    {fmtNum(e.weight)}
                                </Text>
                            </div>
                            {e.reasons.map((r) => (
                                <Text key={r} view='primary-small' color='secondary' tag='div'>
                                    {r}
                                </Text>
                            ))}
                        </div>
                    ))}
                </section>
                <Counterparties title='Крупнейшие получатели платежей' list={f.payment_recipients} />
                <Counterparties title='Крупнейшие отправители платежей' list={f.payment_senders} />
            </div>
        </>
    );
}

function HeroFact({ title, value, note }: { title: string; value: string; note?: string }) {
    return (
        <div className='hero-fact'>
            <Text view='primary-small' className='hero-muted' tag='div'>
                {title}
            </Text>
            <Text view='primary-medium' weight='medium' tag='div'>
                {value}
            </Text>
            {note && (
                <Text view='primary-small' className='hero-muted' tag='div'>
                    {note}
                </Text>
            )}
        </div>
    );
}

function Counterparties({ title, list }: { title: string; list: Counterparty[] }) {
    return (
        <section className='card'>
            <Typography.Title tag='h2' view='xsmall' font='styrene'>
                {title}
            </Typography.Title>
            <Gap size={12} />
            {list.length === 0 ? (
                <Text view='primary-small' color='secondary'>
                    Нет данных о платежах
                </Text>
            ) : (
                <Table compactView={true}>
                    <Table.THead>
                        <Table.THeadCell>Контрагент</Table.THeadCell>
                        <Table.THeadCell textAlign='right' width={100}>
                            Доля
                        </Table.THeadCell>
                    </Table.THead>
                    <Table.TBody>
                        {list.map((c) => (
                            <Table.TRow key={c.id}>
                                <Table.TCell>
                                    <Text view='primary-small' tag='div'>
                                        {c.id}
                                    </Text>
                                    <Text view='primary-small' color='secondary' tag='div'>
                                        {c.okved_name || 'нет в выгрузке компаний'}
                                    </Text>
                                </Table.TCell>
                                <Table.TCell>
                                    <Text view='primary-small' style={{ display: 'block', textAlign: 'right' }}>
                                        {Math.round(c.share * 100)}%
                                    </Text>
                                </Table.TCell>
                            </Table.TRow>
                        ))}
                    </Table.TBody>
                </Table>
            )}
        </section>
    );
}
