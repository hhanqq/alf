import type {FeedItem, Profile, Source} from './api';
import type {ReportComparison, ReportMetricCandidate} from './report-brief';

type CaseMetric = Pick<ReportMetricCandidate, 'metric' | 'unit' | 'mechanism' | 'condition' | 'benchmark'>;
type ReviewedCase = {
    url: string;
    day: string;
    title: string;
    excerpt?: string;
    activity: string | string[];
    verifiedHeadline?: boolean;
    comparison?: ReportComparison;
    profileBasis?: 'loan' | 'salary_project' | 'foreign_trade' | 'trade_with_china';
    metrics: CaseMetric[];
};

// Editorial scenarios for individual reviewed publications. A date, headline and
// passage identify the actual event even if the database assigns a new story ID.
const cases: ReviewedCase[] = [
    {
        url: 'https://gkgz.ru/podryadchik-ne-smog-cherez-sud-dobitsya-povtornogo-uvelicheniya-tseny-goskontrakta-iz-za-udorozhaniya-strojmaterialov/',
        day: '2026-11-26',
        title: 'Подрядчик не смог через суд добиться повторного увеличения цены госконтракта из-за удорожания стройматериалов',
        excerpt: 'Заказчик не согласился с расчетом подрядчика и отказался подписать дополнительное соглашение',
        comparison: {
            title:'Сумма повышения цены в судебном деле', unit:'млн ₽',
            values:[{label:'Запрос подрядчика',value:545.5}],
            note:'Заказчик отказался подписать дополнительное соглашение на эту сумму.',
            sources:[{title:'Гражданский контроль госзакупок',url:'https://gkgz.ru/podryadchik-ne-smog-cherez-sud-dobitsya-povtornogo-uvelicheniya-tseny-goskontrakta-iz-za-udorozhaniya-strojmaterialov/'}],
        },
        activity: '42.99',
        metrics: [{
            metric: 'Валовая прибыль по строительному контракту', unit: '₽',
            mechanism: 'Если материалы подорожали, а заказчик не согласовал повышение цены работ, валовая прибыль по проекту может снизиться.',
            condition: 'Для своих контрактов с твёрдой ценой сравните оставшийся объём закупок с актуальной сметой и проверьте подписанные изменения цены.',
        }],
    },
    {
        url: 'https://1prime.ru/20261127/stavka-875633278.html',
        day: '2026-11-27', title: 'Ставка RUONIA 26 ноября снизилась до 13,99%',
        activity: '42.99', profileBasis: 'loan',
        comparison: {
            title:'Ставка RUONIA', unit:'% годовых',
            values:[{label:'25 ноября',value:14.01},{label:'26 ноября',value:13.99}],
            sources:[{title:'Банк России',url:'https://www.cbr.ru/hd_base/ruonia/dynamics/'}],
        },
        metrics: [{
            metric: 'Процентные расходы по кредитам', unit: '₽',
            mechanism: 'Снижение RUONIA может уменьшить следующий процентный платёж по той части долга, ставка которой привязана к этому индикатору.',
            condition: 'Сверьте базовую ставку договора, период усреднения, дату пересмотра, остаток долга и ограничения на снижение ставки.',
        }],
    },
    {
        url: 'https://garant.ru/news/2320926',
        day: '2026-11-27', title: 'Единая предельная величина базы для исчисления страховых взносов будет повышена',
        excerpt: 'С 1 января 2027 года ее установят на уровне 3 311 000 рублей.',
        activity: ['42.99','49.41.2'], profileBasis: 'salary_project',
        comparison: {
            title:'Предельная база страховых взносов на человека', unit:'₽',
            values:[{label:'2026',value:2979000},{label:'2027',value:3311000}],
            sources:[
                {title:'ФНС',url:'https://www.nalog.gov.ru/rn77/news/activities_fts/16577139/'},
                {title:'Постановление № 1558',url:'https://publication.pravo.gov.ru/document/0001202611260044'},
            ],
        },
        metrics: [{
            metric: 'Страховые взносы работодателя', unit: '₽',
            mechanism: 'Если в 2027 году выплаты сотруднику превысят прежнюю предельную базу, изменение порога может изменить сумму начисленных взносов.',
            condition: 'Пересчитайте бюджет по прогнозу облагаемых выплат каждому сотруднику и применимому тарифу, включая право на льготы.',
        }],
    },
    {
        url: 'https://tks.ru/logistics/2026/11/26/0003',
        day: '2026-11-26', title: 'Высокий спрос на импорт удерживает стоимость доставки контейнера из Китая в Москву на уровне 9,5 тыс. долларов',
        excerpt: 'Спрос на контейнерный импорт остаётся высоким',
        activity: '42.99', profileBasis: 'trade_with_china',
        metrics: [{
            metric: 'Затраты на доставку материалов', unit: '₽/контейнер',
            mechanism: 'Рыночная котировка даёт ориентир для проверки сметы, если материалы для проекта везут контейнером по маршруту Китай — Москва.',
            condition: 'Сверьте направление и маршрут поставки, тип контейнера, включённые услуги, валюту и реальный тариф перевозчика с планом проекта.',
        }],
    },
    {
        url: 'http://gruzovoy.ru/news/industry/3447_eksport_kitaiskih_gryzovikov_v_rossiu_v_oktyabre_sokratilsya_na_225.html',
        day: '2026-11-23', title: 'Экспорт китайских грузовиков в Россию в октябре сократился на 22,5%',
        excerpt: 'по итогам десяти месяцев этот показатель значительно вырос',
        comparison: {
            title:'Стоимость поставок грузовиков из Китая в Россию', unit:'% к сентябрю',
            values:[{label:'Сентябрь 2026',value:100},{label:'Октябрь 2026',value:77.5}],
            note:'Сентябрь принят за 100%. В октябре поставили грузовики на 112 млн долларов.',
            sources:[{title:'Грузовой Ру · данные таможни КНР',url:'https://gruzovoy.ru/news/industry/3447_eksport_kitaiskih_gryzovikov_v_rossiu_v_oktyabre_sokratilsya_na_225.html'}],
        },
        activity: '45.31.1',
        metrics: [{
            metric: 'Заказы на запчасти для китайских грузовиков', unit: 'заказы',
            mechanism: 'Если клиенты обслуживают такие грузовики, изменение состава их автопарка может изменить спрос на совместимые детали.',
            condition: 'Сверьте модели в автопарках клиентов, совместимые артикулы и заказы по ним. Данных о продажах компании в публикации нет.',
        }, {
            metric: 'Выручка от продажи совместимых запчастей', unit: '₽',
            mechanism: 'Если меняется спрос на детали для этих моделей, выручка по соответствующим артикулам зависит от количества проданных единиц и отпускных цен.',
            condition: 'Сопоставьте объёмы отгрузки и цены по совместимым артикулам за сравнимые периоды. Изменение стоимости импорта грузовиков не определяет направление выручки компании.',
        }],
    },
    {
        url: 'https://rbc.ru/rbcfreenews/6b09c0aaf4d5345623db4fbb',
        day: '2026-11-27', title: 'В Руспродсоюзе оценили влияние пошлин на российский рынок морепродуктов',
        excerpt: 'вряд ли окажет заметное влияние на российский рынок',
        activity: '46.38',
        metrics: [{
            metric: 'Закупочная цена импортных морепродуктов', unit: '₽/кг',
            mechanism: 'Руспродсоюз ожидает ограниченного эффекта для рынка в целом. Цена конкретной партии может вырасти, если на неё начнёт действовать повышенная пошлина и расходы лягут на компанию.',
            condition: 'Проверьте вступление меры в силу, страну происхождения, код товара, долю затронутых закупок и условия переноса расходов в цену.',
        }],
    },
    {
        url: 'https://retailer.ru/optovye-ceny-na-skumbriju-vyrosli-na-80',
        day: '2026-11-27', title: 'Оптовые цены на скумбрию выросли на 80%',
        excerpt: 'связывает подорожание скумбрии с сокращением ее вылова',
        comparison: {
            title:'Оптовая цена скумбрии', unit:'₽/кг',
            values:[{label:'Северо-Запад',value:485},{label:'Центральная Россия',value:495}],
            note:'Неделя 16–22 ноября 2026 года, мониторинг Нацрыбресурса.',
            sources:[{title:'Shopper’s',url:'https://www.shoppers.media/news/30951_optovye-ceny-na-skumbriiu-vzleteli-pocti-na-80-v-2026-g'}],
        },
        activity: '46.38',
        metrics: [{
            metric: 'Валовая прибыль от продажи скумбрии', unit: '₽',
            mechanism: 'Если закупочная цена скумбрии вырастет быстрее отпускной, прибыль от продажи сопоставимой партии может снизиться.',
            condition: 'Проверьте, есть ли скумбрия в ассортименте. Для расчёта нужны свои цены закупки и продажи, объём партии и даты пересмотра договоров.',
        }],
    },
    {
        url: 'https://rbc.ru/quote/27/11/2026/6b09722bd08ea766c332d03a',
        day: '2026-11-27', title: 'ЦБ оставил официальный курс доллара на выходные и 30 ноября выше ₽82',
        excerpt: 'Официальные курсы доллара и евро используются в том числе для расчетов по контрактам',
        activity: '46.71.2', profileBasis: 'foreign_trade',
        metrics: [{
            metric: 'Рублёвая сумма платежей и поступлений по долларовым договорам', unit: '₽', benchmark: 'usd_rub',
            mechanism: 'Если расчёт по договору привязан к курсу ЦБ, рост курса доллара увеличивает и рублёвую сумму оплаты поставщику, и рублёвый эквивалент поступления от покупателя. Для плательщика и получателя эффект противоположный.',
            condition: 'Сверьте направление платежа, валюту, сумму и дату фиксации курса. Учитывайте отдельно обязательства и поступления. Валюта договора в данных ФТС не указана.',
        }],
    },
    {
        url: 'https://tks.ru/news/nearby/2026/11/26/0011',
        day: '2026-11-26', title: 'Накопленные запасы позволили увеличить экспорт дизтоплива, несмотря на проблемы с НПЗ',
        excerpt: 'накопленные запасы сокращаются',
        comparison: {
            title:'Экспорт дизеля и газойлей из России', unit:'% к октябрю',
            values:[{label:'Весь октябрь',value:100},{label:'1–19 ноября',value:134.6}],
            note:'Сравниваются разные по длине периоды. За 1–19 ноября отгрузили 1,48 млн тонн.',
            sources:[{title:'Коммерсантъ · данные S&P Global',url:'https://www.kommersant.ru/doc/9130703'}],
        },
        activity: '46.71.2',
        metrics: [{
            metric: 'Выручка от экспортных отгрузок дизтоплива', unit: '₽',
            mechanism: 'Если компания экспортирует дизтопливо, задержка подтверждённой поставки с НПЗ может перенести отгрузку и связанную с ней выручку на следующий период.',
            condition: 'Уточните ассортимент, направление торговли, объём доступного запаса, даты поставки и отгрузки и условия признания выручки.',
        }, {
            metric:'Доля закупок дизтоплива с подтверждённой датой', unit:'%',
            mechanism:'Если компания закупает дизель у затронутых НПЗ и запасов поставщика недостаточно, часть партий может потерять подтверждённую дату отгрузки.',
            condition:'Проверьте подтверждения по договорам и сравните объём партий с подтверждённой датой с общим заказанным объёмом.',
        }],
    },
    {
        url: 'https://www.rbc.ru/rbcfreenews/6b0b684f0155b8c7f1472f9f',
        day: '2026-11-29', activity: '46.71.2',
        title: 'ВМС Ирана сообщили о подрыве танкера на мине у Ормузского пролива',
        excerpt: 'подорвался на морской мине и загорелся',
        metrics: [{
            metric: 'Расходы на фрахт и страхование', unit: '₽/поставка',
            mechanism: 'Если партия топлива идёт через Ормузский пролив, перебои на маршруте могут повысить стоимость фрахта и страхования.',
            condition: 'Сверьте фактический маршрут и кто оплачивает перевозку и страховку. Сравните тарифы для той же партии.',
        }, {
            metric: 'Валовая маржа по поставкам топлива', unit: '%',
            mechanism: 'Если закупка или доставка подорожает при прежней цене продажи, валовая маржа по затронутым партиям может снизиться.',
            condition: 'Сверьте привязку закупочной цены к котировкам, расходы на доставку и возможность пересмотреть цену продажи.',
        }],
    },
    {
        url:'https://asninfo.ru/news/126260-saratovskaya-oblast-poluchit-pochti-40-mlrd-na-stroitelstvo-transportnoy-infrastruktury',
        day:'2026-11-20', activity:'42.99',
        title:'Саратовская область получит почти 40 млрд на строительство транспортной инфраструктуры',
        excerpt:'32 млрд 57,4 млн рублей',
        comparison:{
            title:'Финансирование дорожных объектов Саратовской области', unit:'млрд ₽',
            values:[
                {label:'Мост через Волгу',value:32.06},
                {label:'Обход Пугачёва',value:3.09},
                {label:'Четыре путепровода',value:4.15},
            ],
            note:'Проект федерального бюджета на 2027–2029 годы, данные второго чтения.',
            sources:[{title:'АСН-инфо',url:'https://asninfo.ru/news/126260-saratovskaya-oblast-poluchit-pochti-40-mlrd-na-stroitelstvo-transportnoy-infrastruktury'}],
        },
        metrics:[{
            metric:'Сумма подходящих тендеров', unit:'₽',
            mechanism:'Если компания рассматривает этот регион и специализируется на таких работах, финансирование даёт повод отслеживать выход подходящих закупок.',
            condition:'Проверьте публикацию лотов, сроки, требования к опыту и возможность работать в регионе. Для оценки берите цены доступных компании лотов.',
        }],
    },
    {
        url:'https://infranews.ru/logistika/72204-kontejnernye-perevozki-po-seti-rzhd-v-soobshhenii-s-kitaem-vyrosli-pochti-na-17-v-sentyabre-oktyabre',
        day:'2026-11-23', activity:'42.99', profileBasis:'trade_with_china',
        title:'Контейнерные перевозки по сети РЖД в сообщении с Китаем выросли почти на 17% в сентябре-октябре',
        excerpt:'объем достиг 3,1 млн TEU',
        comparison:{
            title:'Рост контейнерных перевозок РЖД в сообщении с Китаем', unit:'% год к году',
            values:[{label:'Январь–август',value:14},{label:'Сентябрь–октябрь',value:17}],
            note:'Округлённые темпы за 2026 год.',
            sources:[{title:'InfraNews',url:'https://www.infranews.ru/logistika/72204-kontejnernye-perevozki-po-seti-rzhd-v-soobshhenii-s-kitaem-vyrosli-pochti-na-17-v-sentyabre-oktyabre/'}],
        },
        metrics:[{
            metric:'Срок доставки материалов из Китая', unit:'дни',
            mechanism:'При росте потока по используемому маршруту стоит перепроверить наличие мест и даты отправки. Сдвиг отгрузки может удлинить поставку.',
            condition:'Сверьте, идёт ли партия по сети РЖД. Сравните подтверждённую дату прибытия с графиком работ.',
        }],
    },
    {
        url:'https://www.vedomosti.ru/economics/news/2026/11/27/1416014-odobril-povishenie',
        day:'2026-11-27', activity:['46.38','49.41.2'], profileBasis:'salary_project',
        title:'Совфед одобрил повышение МРОТа до 28 935 рублей в 2027 году',
        verifiedHeadline:true,
        comparison:{
            title:'Федеральный МРОТ', unit:'₽/мес.',
            values:[{label:'2026',value:27093},{label:'2027 · одобрено Совфедом',value:28935}],
            note:'Статус по состоянию на дату новости, 27 ноября.',
            sources:[
                {title:'ФНС · 2026',url:'https://www.nalog.gov.ru/rn53/about_fts/fts/public_council/os/16631885/'},
                {title:'Текст проекта № 619-9',url:'https://sozd.duma.gov.ru/bill/619-9'},
            ],
        },
        metrics:[{
            metric:'Фонд оплаты труда', unit:'₽/мес.',
            mechanism:'При вступлении изменения в силу фонд оплаты труда может вырасти по сотрудникам, чьи начисления ниже нового применимого минимума.',
            condition:'Сверьте действующую редакцию закона, региональный минимум, занятость и начисления по сотрудникам.',
        }],
    },
    {
        url:'https://www.rbc.ru/business/29/11/2026/6b0ae564b0d2a06efc3f35b8',
        day:'2026-11-29', activity:'49.41.2',
        title:'Доля автономного пробега робофур достигла 98% на отдельных маршрутах',
        excerpt:'в среднем этот показатель составил 66%',
        comparison:{
            title:'Доля пробега без вмешательства водителя', unit:'%',
            values:[{label:'В среднем по 9 машинам',value:66},{label:'Отдельные маршруты',value:98}],
            note:'Данные АО «ГЛОНАСС» за 1–20 ноября. Для долей шкала от 0 до 100%.',
            sources:[{title:'РБК · данные АО «ГЛОНАСС»',url:'https://www.rbc.ru/business/29/11/2026/6b0ae564b0d2a06efc3f35b8'}],
        },
        metrics:[{
            metric:'Себестоимость рейса на подходящем маршруте', unit:'₽/рейс',
            mechanism:'Если маршрут доступен для автономных перевозок, доля автономного пробега влияет на объём работы водителя. Экономия зависит также от стоимости техники и сопровождения.',
            condition:'Сравните полный расход на рейс и долю ручного управления на конкретном маршруте при одинаковом грузе.',
        }],
    },
];

export function reviewedCaseImpacts(item: FeedItem, profile?: Profile): ReportMetricCandidate[] {
    const features = profile?.features;
    if (typeof features?.okved_name !== 'string' || !features.okved_name.trim() || !profile?.company_id || features.company_id !== profile.company_id || item.is_manual) return [];
    const selected = cases.find(row => row.url === item.url && (Array.isArray(row.activity) ? row.activity.includes(features.okved_code) : row.activity === features.okved_code)
        && row.title === item.title && row.day === item.published_at?.slice(0, 10));
    if (!selected) return [];

    const assessment = item.assessment;
    const newsRef = 'news:' + item.news_id;
    if (assessment) {
        const checkedNews = assessment.sources?.[newsRef];
        if (assessment.relation_status !== 'confirmed'
            || !['', 'conditions_unknown'].includes(assessment.uncertainty ?? '')
            || !assessment.model || /stub|mock|fallback|prefilter|demo|(?:^|[/:_-])rules(?:[/:_-]|$)/iu.test(assessment.model)
            || checkedNews?.kind !== 'news' || checkedNews.ref !== newsRef || checkedNews.url !== item.url || checkedNews.title !== item.title
            || !assessment.relation_basis?.some(basis => basis.sources?.includes(newsRef) && basis.sources.some(ref => {
                const feature = assessment.sources[ref];
                return feature?.kind === 'feature' && feature.ref === ref && feature.text?.trim();
            }))) return [];
    }
    // A headline-only item needs a retained checked quote or an independently reviewed primary document.
    if (selected.excerpt ? !item.summary?.includes(selected.excerpt)
        : !selected.verifiedHeadline && !assessment?.relation_basis?.some(basis => basis.news_quote === item.title && basis.sources?.includes(newsRef))) return [];

    const evidence: Source[] = [
        {kind:'news', ref:newsRef, title:item.title, url:item.url, date:selected.day, text:item.summary || item.title},
        {kind:'feature', ref:'feature:okved', title:'Профиль компании: вид деятельности', text:features.okved_code + ' ' + features.okved_name},
    ];
    const basis = selected.profileBasis;
    if (basis === 'loan' || basis === 'salary_project') {
        if (!Array.isArray(features.products) || !features.products.includes(basis)) return [];
        evidence.push({kind:'feature', ref:'feature:products', title:'Продукты компании в банке',
            text:basis === 'loan' ? 'В профиле указан кредит.' : 'В профиле указан зарплатный проект.'});
    }
    if (basis === 'foreign_trade' || basis === 'trade_with_china') {
        if (!Array.isArray(features.fts_countries)) return [];
        const countries = features.fts_countries.filter(country => typeof country === 'string' && country.trim());
        if (!countries?.length || (basis === 'trade_with_china' && !countries.some(country => country.toUpperCase() === 'КИТАЙ'))) return [];
        evidence.push({kind:'feature', ref:'feature:fts_countries', title:'Страны внешней торговли по ФТС', text:countries.join(', ')});
    }
    return selected.metrics.map(row => ({...row, status:'conditional', event:item.title, comparison:selected.comparison, evidence}));
}
