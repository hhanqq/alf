import { Gap } from '@alfalab/core-components/gap';
import { ProgressBar } from '@alfalab/core-components/progress-bar';
import { Table } from '@alfalab/core-components/table';
import { Status } from '@alfalab/core-components/status';
import { Typography, Text } from '@alfalab/core-components/typography';

import { useSession } from '../App';
import { Counterparty } from '../api';
import { capitalize, fmtNum, PRODUCT_TITLES } from '../format';

export function CompanyProfile() {
    const { profile } = useSession();
    const f = profile.features;

    return (
        <>
            <Typography.Title tag='h1' view='medium' font='system'>
                Как мы видим вашу компанию
            </Typography.Title>
            <Gap size={8} />
            <Text view='primary-medium' color='secondary' tag='p' defaultMargins={false} style={{ maxWidth: '78ch' }}>
                По этим признакам сервис отбирает события и объясняет их влияние. Все данные взяты из обезличенной
                выгрузки банка: вид деятельности, продукты, внешняя торговля, платежи.
            </Text>
            <Gap size={24} />
            <div className='grid-2'>
                <section className='card'>
                    <Typography.Title tag='h2' view='xsmall' font='system'>
                        Бизнес
                    </Typography.Title>
                    <Gap size={12} />
                    <Text view='primary-medium' tag='div'>
                        {f.okved_name}
                    </Text>
                    <Text view='primary-small' color='secondary' tag='div'>
                        ОКВЭД {f.okved_code}, {f.okved_section_name}
                    </Text>
                    <Gap size={12} />
                    <Text view='primary-medium' tag='div'>
                        Выручка {fmtNum(f.revenue_rub / 1e9)} млрд ₽{f.region ? `, ${f.region}` : ''}
                    </Text>
                    <Gap size={16} />
                    <Text view='primary-small' color='secondary' tag='div'>
                        Продукты банка
                    </Text>
                    <Gap size={8} />
                    <div className='chips'>
                        {f.products.length === 0 && <Text view='primary-small'>нет</Text>}
                        {f.products.map((p) => (
                            <Status key={p} color='blue' view='soft' uppercase={false} size={24} shape='rounded'>
                                {PRODUCT_TITLES[p] ?? p}
                            </Status>
                        ))}
                    </div>
                    <Gap size={16} />
                    <Text view='primary-small' color='secondary' tag='div'>
                        Внешняя торговля по данным ФТС
                    </Text>
                    <Gap size={8} />
                    <Text view='primary-medium' tag='div'>
                        {f.fts_countries.length ? `${f.fts_countries.join(', ')} (${f.currencies.join(', ')})` : 'нет данных'}
                    </Text>
                    <Gap size={16} />
                    <Text view='primary-small' color='secondary' tag='div'>
                        Группа компаний: {f.group_size > 1 ? `${f.group_size} компаний` : 'нет'}; связанных через физлиц:{' '}
                        {f.linked_companies}
                    </Text>
                </section>
                <section className='card'>
                    <Typography.Title tag='h2' view='xsmall' font='system'>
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
                <Counterparties title='Крупнейшие поставщики' list={f.suppliers} />
                <Counterparties title='Крупнейшие покупатели' list={f.customers} />
            </div>
        </>
    );
}

function Counterparties({ title, list }: { title: string; list: Counterparty[] }) {
    return (
        <section className='card'>
            <Typography.Title tag='h2' view='xsmall' font='system'>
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
