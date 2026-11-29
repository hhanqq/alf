import type {PromoOfferId} from './offers';

export type ChatPromo = PromoOfferId;

const words = (text: string) => text.toLowerCase().replaceAll('ё', 'е').replace(/[‐‑–—]/gu, '-').replace(/\s+/gu, ' ').trim();
const currency = '(?:валют(?:у|ы|ой|е|а)|юан[а-я]*|доллар[а-я]*|евро|дирхам[а-я]*|тенге|фунт[а-я]*|cny|usd|eur)';
const exchangeVerb = '(?:купить|докупить|покупаем|обменять|поменять|конвертировать|покупк[ауие]|покупать|обмен)';
const buying = new RegExp(`(?:^|[^а-яa-z])${exchangeVerb} (?:(?:еще|немного|больше|нужную|иностранную|китайские|американские|недостающие|[0-9., ]+) )?${currency}(?![а-яa-z])`, 'u');
const exchangeRubles = new RegExp(`(?:обменять|поменять|конвертировать|перевести) рубл[а-я]* (?:на|в) ${currency}(?![а-яa-z])`, 'u');
const reverseBuying = new RegExp(`${currency} (?:надо |нужно |хочу |хотим )?(?:купить|докупить|обменять|поменять|конвертировать)(?![а-я])`, 'u');
const trade = /(?:^|[^а-я])(?:вэд|импорт[а-я]*|экспорт[а-я]*|внешнеторгов[а-я]*|инвойс[а-я]*|справк[а-я]* о подтверждающих документах|валютн[а-я]* (?:контрол|платеж|расчет|контракт)|иностранн[а-я]* (?:поставщик|контрагент)|зарубежн[а-я]* (?:поставщик|контрагент))/u;
const foreignPayment = new RegExp(`(?:платеж|оплат|платим|платить|расчет|рассчит|заплат|перев[ое]|контракт|поставщик)[^.!?]{0,65}${currency}(?![а-яa-z])`, 'u');
const plannedPayment = /(?:платим|оплатим|заплатим|предстоит (?:платеж|оплата)|предстоящий платеж|(?:нужно|надо|хотим|планируем|как) (?:оплатить|заплатить|перевести|рассчитаться))/u;
const supplier = /(?:поставщик|контрагент|по (?:импортному|внешнеторговому) контракту)/u;
const document = /(?:документ[а-я]*|справк[а-я]*|инвойс[а-я]*)/u;
const documentTask = /(?:подготов|оформ|заполн|провер|собра|собир|прилож|прилаг|подат|подач|подгруз|отправ|передат|каки[ех]|нужн|требу|комплект|перечень|список)/u;
const shortDocumentTask = /^(?:(?:давайте|хочу|нужно|надо|помоги(?:те)?|как) )*(?:подготовить|оформить|заполнить|проверить|собрать) (?:пакет )?(?:документ[а-я]*|справк[а-я]*)[.!?]?$/u;
const refusal = /(?:^|[^а-я])(?:не (?:хоч[уе]|хотим|нуж|надо|интерес|планир|собира|буд|покуп|куп|готов|требу|предлаг|показыв|оформ|меня|обмен|подключ)|неинтерес|без (?:предложений|рекламы)|уже (?:куп|обмен|оформ|подготов|подключ)|откаж|отказыва)/u;
const freeOnly = /(?:только|исключительно) (?:бесплатн|без (?:комисси|оплат|плат))|(?:платн[а-я]* (?:вариант|услуг[а-я]*|тариф[а-я]*|предложени[а-я]*)|комиссия) (?:мне |нам )?не подход|без платных (?:услуг|предложений)|не (?:хотим|хочу|будем|готовы) платит/u;
const declinesOffers = (text: string) => refusal.test(text) || freeOnly.test(text);
const analytical = /(?:сравни|чем отличается|в чем разниц|влияни|повлия|влияет|прогноз|динамик|марж|что (?:значит|такое)|почему|зачем|стоит ли|выгодно ли|как работает|как устроен|новост|что изменил|объясни смысл|риск[аиуов]* (?:от |при )?покупки)/u;

export function hasChatTradeContext(question: string): boolean {
    const text = words(question);
    return !declinesOffers(text) && (trade.test(text) || foreignPayment.test(text));
}

// Explicit product requests and concrete jobs are matched separately. A product mentioned
// in reporting or a general discussion is not itself a request to use it.
const commercialIntent = /(?:нуж|надо|необход|интересу|прошу|хочу|хотим|планиру|ищем|ищу|можно ли|помоги|подбер|подобра|подключ|оформ|заказа|получить|открыть|заключить|купить|рассчитать|узнать|подскаж|услови|тариф|стоимост|сколько стоит|сколько (?:плат|стоит)|комисси|какая премия|подать заявку|как (?:взять|провести|использовать))/u;
const historyOrNews = /(?:компания|банк|компании|рынок|конкурент[а-я]*) [^.!?]{0,25}(?:оформил|открыл|подключил|продал)|(?:в прошлом году|раньше|вчера) (?:оформили|взяли|купили)|(?:уже |вчера )(?:оплатил|получил|заключил|перевел)/u;
const customs = /тамож|пошлин/u;
const vat = /(?:^|[^а-я])ндс(?:$|[^а-я])/u;
const guaranteed = /гаранти|обеспечени|обеспечить/u;
const contract = /контракт|тендер|госзакуп|госзаказ/u;
const factoring = /факторинг/u;
const seller = /мы (?:как )?(?:поставщик|продавец)|нам платят|нам заплат|мы отгру|уже отгру[зж]|мы поставляем|отгрузили|продаем [^.!?]{0,35}отсроч|факторинг[а-я]* (?:для )?поставщик/u;
const buyer = /мы (?:как )?(?:покупател|заказчик)|оплачиваем поставщику|мы закупаем|мы приобретаем|(?:факторинг[а-я]* (?:для )?покупател|закупочн[а-я]* факторинг|реверсивн[а-я]* факторинг)/u;
const deferred = /отсроч|постоплат|платит через|оплатит через|оплата через|до оплаты|раньше оплаты|до расчет[а-я]* (?:с |от )?покупател/u;
const earlyMoney = /деньги|финансирован|средств|оплатить (?:следующ|новую) (?:закупку|партию)|профинансир/u;
const supplierPays = /(?:комисси[а-я]*|финансировани[а-я]*|вознаграждени[а-я]*) [^.!?]{0,18}(?:платит|оплачивает|за счет) (?:сам )?поставщик|поставщик (?:сам )?(?:платит|оплачивает) (?:комисси|финансирован|вознагражден)/u;
const buyerPays = /(?:мы|сами|покупатель|покупатели) (?:сами? |по договору )?(?:будем |будет )?(?:оплачива|оплатим|платим|платит|платят)[^.!?]{0,22}(?:финансирован|комисси|вознагражден)|(?:комисси[а-я]*|финансировани[а-я]*|вознаграждени[а-я]*) [^.!?]{0,25}(?:оплачиваем мы|оплачивает покупатель|платит покупатель|платим мы|за наш счет|за счет покупателя)|(?:комисси[а-я]*|оплата) на покупателе/u;
const guaranteeContract = /заявк|обязательств|аванс|исполнени|исполнить|тендер|участи[ея] в (?:закупк|торг)/u;
const finance = /кредит|финансирован|профинансир|привлечь (?:деньги|средства)|деньги (?:нужны|на)|нужны (?:деньги|средства)|занять (?:средства|деньги)/u;
const shortage = /кассов[а-я]* разрыв|(?:не хвата[ею]т|нехватк[а-я]*|дефицит|недостат[оа]к) (?:[а-я]+ ){0,2}(?:денег|средств|ликвидности)|(?:денег|средств) (?:пока )?не хвата[ею]т|уйти в минус по счету/u;
const working = /пополн[а-я]* (?:оборотн|запас)|оборотн[а-я]* средств|оборотку|парти[юи] (?:товара|сырья|материалов)|закупк[ауи] (?:сырья|материалов|товара)|текущ[иех]+ (?:расход|закупк)/u;
const investment = /модернизац|расширени[ея] (?:бизнеса|производства|мощност)|построить (?:цех|завод|склад)|нов[а-я]* (?:цех|производственн[а-я]* лини)|покупк[ауи] оборудовани|капитальн[а-я]* вложен/u;
const floating = /плавающ[а-я]* (?:процентн[а-я]* )?ставк|плавающ[а-я]* процент/u;
const cap = /ограничить|потолок|верхн[а-я]* (?:границ|предел)|максимальн[а-я]* ставк|защититься от роста/u;
const fixedRate = /фиксированн[а-я]*|зафиксирова/u;
const futureFx = new RegExp(currency+'|валютн[а-я]*|курс', 'u');
const freeChoice = /право (?:купить|отказаться)|без обязательства|сохранить (?:выгод|возможность)|воспользоваться (?:выгодным|лучшим) курсом/u;
const reverseExchange = /обратн[а-я]* (?:обмен|выкуп|конверси)|обменять обратно|поменять обратно/u;
const contractWork = /исполнени[ея] (?:подписанного |государственного |заключенного )?(?:контракта|госконтракта)|выполнени[ея] (?:работ по |обязательств по )?(?:подписанному |заключенному )?(?:договору|контракту)|работ[ыа] по (?:подписанному |заключенному )?(?:гос)?контракту/u;
const salary = /зарплат|заработн[а-я]* плат/u;
const payingStaff = /перечисл|выплачива|выплат|переводить|платить|организова|начисля/u;
const employee = /сотрудник|работник|персонал|команде|по реестру/u;
const fundsMissingForCustoms = (t: string) => customs.test(t) && shortage.test(t);
const enhanced = /расширенн[а-я]* (?:банковск[а-я]* )?сопровожден/u;
const agreement = /(?:предусмотр|прописан|указан|требовани|закреплен)[^.!?]{0,55}(?:контракт|договор)|(?:контракт|договор)[^.!?]{0,80}(?:предусмотр|прописан|указан|требует|закреплен)/u;
const paid = /(?:^|[^а-я])платн[а-я]* (?:расширенн|банковск|вариант|сопровожден)|(?:комисси[а-я]*|оплат[а-я]*|вознаграждени[а-я]*|плат[ау]) (?:согласован|подтвержден|предусмотр|указан)|согласован[а-я]* (?:плат[ау]|оплат[ау]|комисси[юя])/u;
const commercialContract = /коммерческ[а-я]* (?:контракт|договор|сделк)/u;
const unconfirmedSupport = /(?:услови[а-я]*|плат[а-я]*|комисси[а-я]*|подтверждения|пункта) (?:пока |еще )?нет|(?:не |не был[аои]? )(?:предусмотр|прописан|указан|согласован|подтвержден)|не (?:знаем|знаю|ясно)|неясно|неизвестно|есть ли|предусмотрен[оаы]? ли|если (?:в |по |контракт|договор)|без (?:такого |этого )?условия/u;
const paidSupport = (t: string) => enhanced.test(t) && !unconfirmedSupport.test(t) && paid.test(t) &&
    (agreement.test(t) || (commercialContract.test(t) && commercialIntent.test(t)));
const shortDocuments = (t: string, previous: string) => shortDocumentTask.test(t) && hasChatTradeContext(previous);
type Rule = {
    name: RegExp;
    job: (text: string) => boolean;
    eligible?: (text: string) => boolean;
};

// The catalogue's type forces every product to have its own selection rule.
const rules: Record<PromoOfferId, Rule> = {
    'rate-option': {
        name: /процентн[а-я]* опцион|опцион[а-я]* на (?:процентную )?ставку/u,
        job: t => floating.test(t) && cap.test(t),
    },
    'refinancing': {
        name: /рефинансир[а-я]*|перекредитова[а-я]*/u,
        job: t => /заменить|погасить|закрыть/.test(t) && /действующ|старый|текущий|имеющийся/.test(t) && /кредит/.test(t) && /нов[а-я]* (?:кредит|займ)|друг[а-я]* банк/.test(t),
    },
    'currency-option': {
        name: /валютн[а-я]* опцион|опцион[а-я]* на (?:валют|юан|доллар|евро)/u,
        job: t => futureFx.test(t) && freeChoice.test(t) && /курс|платеж|валют|хеджир/.test(t),
    },
    'conversion': {
        name: /конверси[а-я]* валют[а-я]*|конвертаци[а-я]* валют[а-я]*/u,
        job: t => (buying.test(t) || exchangeRubles.test(t) || reverseBuying.test(t)) && !freeChoice.test(t) && !reverseExchange.test(t),
    },
    'working-capital': {
        name: /оборотн[а-я]* кредит|кредит[а-я]* на оборот[а-я]*/u,
        job: t => (finance.test(t) || /пополнить оборотн[а-я]* средств/.test(t)) && working.test(t) && !contractWork.test(t),
    },
    'overdraft': {
        name: /овердрафт[а-я]*/u,
        job: t => shortage.test(t) && /закрыть|перекрыть|покрыть|пережить|не хвата[ею]т|до (?:оплаты|поступления)|в минус/.test(t),
        eligible: t => !customs.test(t),
    },
    'supplier-factoring': {
        name: /факторинг[а-я]*(?: (?:для )?поставщик[а-я]*)?/u,
        job: t => seller.test(t) && deferred.test(t) && earlyMoney.test(t),
        eligible: t => seller.test(t) && !buyer.test(t),
    },
    'alfa-security': {
        name: /альфа[- ]безопасност[а-я]*/u,
        job: t => /(?:проверить|проверим|проверять|проверка|проверки|оценить надежность) (?:[а-я]+ ){0,3}(?:контрагент|поставщик|подрядчик|перевозчик)|консультаци[а-я]* юриста|проконсультироваться с юристом/.test(t),
    },
    'letter-of-credit': {
        name: /аккредитив[а-я]*/u,
        job: t => /(?:оплат|перечисл|заплат|платить|рассчит)/.test(t) && /(?:только |лишь )?(?:после|при) (?:предоставления|представления|предъявления|предоставлении|получения|проверки) (?:[а-я]+ ){0,3}документ/.test(t),
    },
    'international-transfer': {
        name: /международн[а-я]* перевод[а-я]*|трансграничн[а-я]* платеж[а-я]*/u,
        job: t => plannedPayment.test(t) && supplier.test(t) && (hasChatTradeContext(t) || /за рубеж|в кита[йе]/u.test(t)),
    },
    'currency-control': {
        name: /валютн[а-я]* контрол[а-я]*/u,
        job: t => document.test(t) && documentTask.test(t) && hasChatTradeContext(t),
    },
    'customs-guarantee': {
        name: /таможенн[а-я]* гаранти[а-я]*/u,
        job: t => customs.test(t) && guaranteed.test(t) && /платеж|пошлин|гаранти/.test(t),
    },
    'contract-guarantee': {
        name: /(?:банковск[а-я]* )?гаранти[а-я]* (?:по|для|на) (?:[а-я]+ ){0,3}(?:контракт|тендер|возврат аванса|заявк)/u,
        job: t => guaranteed.test(t) && guaranteeContract.test(t) && (contract.test(t) || /возврат[а-я]* аванс/.test(t)),
        eligible: t => !vat.test(t) && !customs.test(t),
    },
    'contract-credit': {
        name: /(?:кредит|финансирование) на исполнение (?:подписанного )?(?:гос)?контракта/u,
        job: t => finance.test(t) && contractWork.test(t),
    },
    'vat-guarantee': {
        name: /гаранти[а-я]* (?:для |под )?(?:возмещени[а-я]*|возврат[а-я]*)(?: сумм[а-я]*)? ндс/u,
        job: t => vat.test(t) && /возместить|возмещени|вернуть|возврат/.test(t) && (guaranteed.test(t) || /заявительн|ускоренн/.test(t)),
    },
    'payroll': {
        name: /зарплатн[а-я]* проект[а-я]*/u,
        job: t => salary.test(t) && payingStaff.test(t) && employee.test(t),
    },
    'rate-swap': {
        name: /процентн[а-я]* своп[а-я]*/u,
        job: t => floating.test(t) && fixedRate.test(t) && /обмен|замен|помен|перейти|перевести/.test(t),
    },
    'currency-forward': {
        name: /валютн[а-я]* форвард[а-я]*|форвард[а-я]* (?:на|по) (?:валют|юан|доллар)/u,
        job: t => /зафиксир|фиксир[а-я]* курс|закрепить курс/.test(t) && /курс/.test(t) && /будущ|дат|платеж|контракт|через|месяц|недел/.test(t) && !freeChoice.test(t),
    },
    'currency-swap': {
        name: /валютн[а-я]* своп[а-я]*/u,
        job: t => futureFx.test(t) && reverseExchange.test(t),
    },
    'investment-credit': {
        name: /инвестиц[а-я]* кредит[а-я]*|инвесткредит[а-я]*/u,
        job: t => finance.test(t) && investment.test(t),
    },
    'online-acquiring': {
        name: /(?:интернет|онлайн)[- ]эквайринг[а-я]*/u,
        job: t => /на сайте|в (?:[а-я]+ )?(?:приложении|интернет-магазине)|онлайн|по ссылке/.test(t) &&
            (/(?:принимать|прием|подключить|организовать) (?:[а-я]+ ){0,3}(?:оплат|платеж|карт)/.test(t) ||
             (/расплачива[а-я]* карт|платить картой|оплачивать картой/.test(t) && /подключ|настро|организова/.test(t))),
    },
    'buyer-factoring': {
        name: /факторинг[а-я]*(?: (?:для )?покупател[а-я]*)?/u,
        job: t => buyer.test(t) && deferred.test(t) && /поставщик|финансирован/.test(t),
        eligible: t => buyer.test(t) && !seller.test(t) && buyerPays.test(t) && !supplierPays.test(t),
    },
    'business-one': {
        name: /business one|бизнес уан|корпоративн[а-я]* карт[а-я]*/u,
        job: t => /карт[а-я]*/.test(t) && /командиров|подотчет|представительск|расход[а-я]* сотрудник|лимит[а-я]* (?:рабочих )?расход/.test(t),
    },
    'enhanced-support': {
        name: enhanced,
        job: paidSupport,
        eligible: paidSupport,
    },
    'customs-overdraft': {
        name: /овердрафт[а-я]* (?:[а-я]+ ){0,3}таможенн[а-я]*|таможенн[а-я]* овердрафт[а-я]*/u,
        job: fundsMissingForCustoms,
    },
};

const ids = Object.keys(rules) as PromoOfferId[];
const shortTermsRequest = /^(?:а |да,? )?(?:(?:какие|покажи(?:те)?|узнать|хочу узнать|интересуют) (?:условия|тарифы?)|сколько стоит|какая комиссия|условия|стоимость)[.!?]?$/u;
const shortRole = /^(?:мы |со стороны |для )?(?:поставщик[а-я]*|покупател[а-я]*)[.!?]?$/u;

export function selectChatPromo(question: string, previousQuestion = ''): ChatPromo | undefined {
    const current = words(question);
    const previous = words(previousQuestion);
    if (declinesOffers(current) || historyOrNews.test(current) || analytical.test(current)) return;
    let text = current;
    if (shortDocuments(current, previous)) return freeOnly.test(previous) ? undefined : 'currency-control';
    if (shortTermsRequest.test(current)) {
        if (!previous || declinesOffers(previous) || analytical.test(previous)) return;
        text = previous + '. ' + current;
    } else if (/^(?:да[, ]+)?(?:комиссию|финансирование|вознаграждение|мы (?:сами )?оплачиваем)/u.test(current) &&
               buyerPays.test(current) && buyer.test(previous) && factoring.test(previous) && !declinesOffers(previous)) {
        text = previous + '. ' + current;
    } else if (shortRole.test(current) && factoring.test(previous) && !declinesOffers(previous)) {
        text = previous + '. мы ' + current.replace(/^(?:мы |со стороны |для )/u, '') + '. Нужны условия.';
    }

    const candidates = ids.filter(id => {
        const rule = rules[id];
        if (rule.eligible && !rule.eligible(text)) return false;
        const name = rule.name.exec(text)?.[0];
        const exactName = name !== undefined && text.replace(/[.!?]+$/u, '') === name;
        return rule.job(text) || Boolean(name && (commercialIntent.test(text) || exactName));
    });
    // A concrete banking mechanism takes precedence over the broader payment it serves.
    const specific = candidates.filter(id => id !== 'international-transfer' || candidates.length === 1);
    return specific.length === 1 ? specific[0] : undefined;
}

const credit = /кредит|кредитован/;
const marketLinkedRate = /ставк[а-я]*.{0,35}(?:привязан|ключев|плавающ)|привязан[а-я]*.{0,35}(?:ключев|ставк|рыночн[а-я]* индикатор)/;
const interestPressure = /(?:рост|увелич|вырос|выраст|дороже|удорож|повыс|сдерж|огранич|бюджет)[^.!?]{0,70}(?:платеж|расход|стоимост|обслуживан|ставк)|(?:платеж|расход|стоимост[а-я]* обслуживан)[^.!?]{0,70}(?:рост|вырос|выраст|дороже|удорож|повыс|бюджет)/;
const plannedForeignDeal = /предсто|планир|будущ|незакрыт|обязательств|по (?:внешнеторгов[а-я]*|импортн[а-я]*) контракт|номинирован|оплат[а-я]* к /;
const fxPressure = /(?:ослаблен|укреплен|волатильност|колебан|рост|изменен)[^.!?]{0,50}(?:рубл|курс|валют)|курсов[а-я]* риск/;
const adverseFx = /(?:увелич|удорож|повыс|выраст)[^.!?]{0,52}(?:затрат|расход|стоимост|платеж)|(?:сниз|сократ|уменьш|сжать)[^.!?]{0,52}(?:выручк|доход|марж)|(?:затрат|расход|стоимост|платеж)[^.!?]{0,52}(?:увелич|выраст|дорож)|зафиксир|хеджир/;
const companyCounterparty = /(?:ваш[а-я]*|у компании|компани[яию])[^.!?]{0,75}(?:контрагент|поставщик|подрядчик)|у (?:ваших|своих) (?:контрагент|поставщик|подрядчик)/;
const counterpartyCheck = /надежност|риски? (?:сделки|контрагент)|провер(?:ьте|ить)[^,.!?]{0,65}(?:связ[ьи]|связан|благонадежност|статус[а-я]* [^,.!?]{0,8}(?:контрагент|поставщик|подрядчик))|санкцион|согласовани[а-я]* ofac|членств[а-я]* (?:в (?:проектн[а-я]* )?)?сро/;
const supplierDueLater = /(?:до|ожида[а-я]*|задерж[а-я]*|перенос[а-я]*)[^.!?]{0,35}(?:оплат[а-я]*|поступлен[а-я]*|выручк[а-я]*)|между.{0,45}платеж.{0,70}поступлен/;
const noNeedForService = /нет (?:нужды|необходимости|потребности)|(?:услуг[аи]|финансировани[ея]|кредит|гаранти[яи]) не требу|не связан[а-я]* с (?:вашей |этой )?компани/;

export function selectEventPromo(claim: string): PromoOfferId | undefined {
    const text = words(claim);
    if (declinesOffers(text) || historyOrNews.test(text) || noNeedForService.test(text)) return;
    const candidates = ids.filter(id => {
        const rule = rules[id];
        if (rule.eligible && !rule.eligible(text)) return false;
        if (id === 'overdraft') return shortage.test(text) && supplierDueLater.test(text);
        if (id === 'rate-option') return credit.test(text) && (floating.test(text) || marketLinkedRate.test(text)) &&
            (cap.test(text) || interestPressure.test(text)) && (!fixedRate.test(text) || /при фиксированн/.test(text));
        if (id === 'payroll') return rule.job(text) && /организ|настро|подключ|реестр|способ[а-я]* (?:выплат|перечислен)/.test(text);
        if (id === 'alfa-security') return rule.job(text) || (companyCounterparty.test(text) && counterpartyCheck.test(text)) ||
            (/членств[а-я]*.{0,35}сро/.test(text) && /договор|контракт|подряд/.test(text));
        return rule.job(text);
    });
    const specific = candidates.length > 1 ? candidates.filter(id => id !== 'international-transfer') : candidates;
    if (specific.length !== 0) return specific.length === 1 ? specific[0] : undefined;
    if (plannedForeignDeal.test(text) && foreignPayment.test(text) && fxPressure.test(text) && adverseFx.test(text) && !freeChoice.test(text)) return 'currency-forward';
}
