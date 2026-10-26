"""Разметка по словарю основ слов — запасной путь, когда LLM недоступна или кончился бюджет.

Порт internal/mlstub/enrich.go: те же правила, чтобы fallback вёл себя как заглушка.
"""

import re

from .taxonomy import FACTORS

MODEL = "rules-fallback"
PROMPT_VERSION = "rules-v1"

FACTOR_RULES = {
    "key_rate": [["ключев", "ставк"], ["денежно-кредитн"], ["ставк", "цб"], ["ставк", "регулятор"]],
    "fx": [["курс"], ["юан"], ["доллар"], ["валют"], ["рубль", "ослаб"], ["рубля"]],
    "inflation": [["инфляц"], ["дефляц"], ["подорож"], ["цены"], ["цен", "рост"]],
    "consumer_demand": [["розничн"], ["потребител"], ["ритейл"], ["общепит"], ["ресторан"], ["продаж", "автомоб"]],
    "construction": [["строител"], ["застройщ"], ["девелопер"], ["ипотек"], ["новострой"]],
    "real_estate": [["недвижим"], ["аренд"]],
    "oil_fuel": [["нефт"], ["бензин"], ["дизел"], ["топлив"], ["нпз"], ["азс"]],
    "metals": [["металлург"], ["сталь"], ["сталел"], ["арматур"], ["металлопрокат"], ["прокат"], ["золот"],
               ["алюмини"], ["никел"]],
    "agro_food": [["зерн"], ["пшениц"], ["урожа"], ["сельхоз"], ["агро"], ["продовольств"], ["плодоовощ"]],
    "energy": [["электроэнерг"], ["энергосистем"], ["газпром"], ["угольн"], ["энергетик"]],
    "logistics": [["ржд"], ["перевоз"], ["перевозк"], ["логист"], ["грузо"], ["фрахт"], ["контейнер"]],
    "trade_sanctions": [["санкц"], ["экспорт"], ["импорт"], ["пошлин"], ["внешнеэконом"]],
    "tax_regulation": [["налог"], ["фнс"], ["ндс"], ["отчётност"], ["отчетност"], ["законопроект"], ["госдум"]],
    "labor_market": [["зарплат"], ["безработ"], ["рынок", "труда"], ["вакансий"]],
    "budget_gov": [["бюджет"], ["госзаказ"], ["госконтракт"], ["нацпроект"], ["субсиди"]],
    "finance": [["облигац"], ["офз"], ["биржа"], ["биржи"], ["дивиденд"], ["кредитован"], ["выручк"], ["прибыл"],
                ["рсбу"], ["мсфо"]],
}

DIVISION_RULES = [
    ([["бензин"], ["топлив"], ["дизел"], ["нефтепродукт"]], [19, 46, 47]),
    ([["зерн"], ["пшениц"]], [1, 46]),
    ([["арматур"], ["сталь"], ["металлопрокат"], ["прокат"]], [24, 46, 41, 42]),
    ([["новострой"], ["застройщ"], ["девелопер"], ["ипотек"]], [41, 68]),
    ([["ресторан"], ["общепит"]], [56]),
    ([["одежд"]], [14, 47]),
    ([["ржд"], ["перевоз"], ["перевозк"], ["грузоперевоз"]], [49, 52]),
    ([["импортёр"], ["импортер"], ["оптов"]], [46]),
    ([["розничн"], ["ритейл"]], [47]),
    ([["автомоб", "продаж"]], [45]),
    ([["электроник"], ["бытов"]], [46, 47]),
    ([["дорожн"], ["инфраструктур"]], [42]),
]

COUNTRY_RULES = {
    "КИТАЙ": [["китай"], ["китая"], ["кнр"], ["китайск"]], "ТУРЦИЯ": [["турци"], ["турецк"]],
    "ОАЭ": [["оаэ"], ["эмират"]], "ИНДИЯ": [["индия"], ["индии"], ["индию"], ["индией"], ["индийск"]],
    "КАЗАХСТАН": [["казахстан"]], "ГРУЗИЯ": [["грузия"], ["грузии"], ["грузию"], ["грузией"], ["грузинск"]],
    "БЕЛАРУСЬ": [["беларус"], ["белорус"]], "УЗБЕКИСТАН": [["узбекистан"]], "США": [["сша"], ["американск"]],
    "ГЕРМАНИЯ": [["германи"]],
}

CURRENCY_RULES = {"CNY": [["юан"]], "USD": [["доллар"]], "EUR": [["евро"]], "TRY": [["лир"]]}

EVENT_TYPE_BY_FACTOR = {
    "key_rate": "monetary_policy", "fx": "fx", "inflation": "prices", "oil_fuel": "commodity_prices",
    "metals": "commodity_prices", "agro_food": "commodity_prices", "tax_regulation": "regulation",
    "trade_sanctions": "trade", "logistics": "tariffs", "consumer_demand": "demand", "construction": "industry",
    "budget_gov": "budget", "labor_market": "labor", "finance": "markets",
}

REGULATORS = [
    ([["банк", "россии"], ["цб"]], {"name": "Банк России", "type": "regulator"}),
    ([["правительств"]], {"name": "Правительство РФ", "type": "government"}),
    ([["минфин"]], {"name": "Минфин России", "type": "government"}),
    ([["фнс"]], {"name": "ФНС России", "type": "regulator"}),
    ([["фас"]], {"name": "ФАС России", "type": "regulator"}),
    ([["ржд"]], {"name": "РЖД", "type": "company"}),
]

OFFICIAL_SOURCES = {"cbr-press", "cbr-events", "government"}

_WORD = re.compile(r"[\w-]+", re.UNICODE)


def words(text: str) -> list[str]:
    return [w for w in _WORD.findall(text.lower().replace("_", " ")) if w]


def match(rule: list[list[str]], ws: list[str]) -> bool:
    return any(all(any(w.startswith(p) for w in ws) for p in group) for group in rule)


def mentions(rule: list[list[str]], ws: list[str]) -> int:
    return sum(1 for w in ws if any(w.startswith(p) for group in rule for p in group))


def sentences(text: str, n: int) -> list[str]:
    out = []
    text = text.strip()
    while text and len(out) < n:
        m = re.search(r"[.!?]", text)
        if not m:
            out.append(text)
            break
        out.append(text[: m.end()].strip())
        text = text[m.end():].strip()
    return out


def empty_enrichment(model: str, prompt_version: str) -> dict:
    return {
        "relevant": False, "event_type": "other", "factors": [], "okved_sections": [], "okved_divisions": [],
        "countries": [], "currencies": [], "commodities": [], "entities": [], "key_facts": [],
        "importance": 0.0, "effective_date": "", "model": model, "prompt_version": prompt_version,
        "impact": "",  # механизм влияния своими словами — только у LLM-разметки; backend пока не хранит
    }


def enrich(news: dict) -> dict:
    """Разметка новости правилами."""
    title, summary, body = news.get("title") or "", news.get("summary") or "", news.get("body") or ""
    # Смысл новости — в заголовке и начале текста; длинные интервью иначе набирают случайные факторы.
    ws = words(f"{title} {summary} {body[:1500]}")
    e = empty_enrichment(MODEL, PROMPT_VERSION)

    title_words = words(title)
    factors = [f for f in FACTORS if match(FACTOR_RULES[f], title_words)]
    title_factors = len(factors)
    body_factors = [f for f in FACTORS if f not in factors and match(FACTOR_RULES[f], ws)]
    body_factors.sort(key=lambda f: -mentions(FACTOR_RULES[f], ws))  # стабильная сортировка, как в Go
    factors += body_factors
    e["factors"] = factors

    for rule, divisions in DIVISION_RULES:
        if match(rule, ws):
            for d in divisions:
                if d not in e["okved_divisions"]:
                    e["okved_divisions"].append(d)
    e["countries"] = sorted(c for c, r in COUNTRY_RULES.items() if match(r, ws))
    e["currencies"] = sorted(c for c, r in CURRENCY_RULES.items() if match(r, ws))
    e["entities"] = [dict(ent) for rule, ent in REGULATORS if match(rule, ws)]

    # Деловая новость: фактор в заголовке или несколько факторов в тексте. Иначе это упоминание вскользь.
    e["relevant"] = title_factors > 0 or len(factors) >= 4
    e["event_type"] = EVENT_TYPE_BY_FACTOR.get(factors[0], "other") if factors else "other"
    importance = min(0.9, 0.3 + 0.2 * title_factors + 0.05 * (len(factors) - title_factors))
    if news.get("source") in OFFICIAL_SOURCES:
        importance = min(1.0, importance + 0.2)
    if any(ent["type"] in ("regulator", "government") for ent in e["entities"]):
        importance = min(1.0, importance + 0.1)
    e["importance"] = round(importance, 3)
    e["key_facts"] = sentences(summary or title, 2)
    return e
