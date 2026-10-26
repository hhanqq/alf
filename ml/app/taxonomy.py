"""Словари контракта: факторы, роли, типы событий, ОКВЭД, страны ФТС.

Факторы, роли и веса ролей — копия internal/taxonomy (Go): при изменении там нужно поменять и здесь.
"""

from pathlib import Path

FACTORS = [
    "key_rate", "fx", "inflation", "consumer_demand", "construction", "real_estate", "oil_fuel", "metals",
    "agro_food", "energy", "logistics", "trade_sanctions", "tax_regulation", "labor_market", "budget_gov", "finance",
]

FACTOR_TITLE = {
    "key_rate": "ключевая ставка и стоимость долга",
    "fx": "курсы валют",
    "inflation": "инфляция и цены",
    "consumer_demand": "потребительский спрос",
    "construction": "строительство и ипотека",
    "real_estate": "недвижимость",
    "oil_fuel": "нефть и топливо",
    "metals": "металлы",
    "agro_food": "агропром и продовольствие",
    "energy": "энергетика и тарифы",
    "logistics": "логистика и перевозки",
    "trade_sanctions": "внешняя торговля и санкции",
    "tax_regulation": "налоги и регулирование",
    "labor_market": "рынок труда",
    "budget_gov": "бюджет и госзаказ",
    "finance": "финансовые рынки и банки",
}

# Роли, которые backend принимает в matches (taxonomy.Roles).
ROLES = ["owner", "ceo", "cfo", "chief_accountant", "treasurer", "commercial_director", "procurement_head",
         "logistics_head", "foreign_trade_head", "hr_director", "c_level", "other"]

# Older backend schemas keep these codes in users, cookies and feed_items. Normalize only ML
# semantics; rank responses must retain the exact dialect requested by their backend.
ROLE_ALIASES = {"commercial": "commercial_director", "procurement": "procurement_head",
                "foreign_trade": "foreign_trade_head", "hr": "hr_director"}


def canonical_role(role: str) -> str:
    return ROLE_ALIASES.get(role, role)

ROLE_FACTOR_WEIGHT = {
    "treasurer": {"key_rate": 1.6, "fx": 1.6, "finance": 1.4, "inflation": 1.1},
    "cfo": {"key_rate": 1.4, "fx": 1.3, "tax_regulation": 1.5, "inflation": 1.2, "finance": 1.2},
    "chief_accountant": {"tax_regulation": 3.0, "labor_market": 1.3, "key_rate": 0.8, "fx": 0.9},
    "ceo": {"consumer_demand": 1.2, "construction": 1.2, "trade_sanctions": 1.2, "logistics": 1.1},
    "owner": {"consumer_demand": 1.2, "construction": 1.2, "trade_sanctions": 1.2, "budget_gov": 1.1},
    # Новые роли — стартовые настройки раздела 9 спецификации, как в internal/taxonomy (RoleFactorWeight), а не
    # откалиброванные значения. Закупкам товарный фактор задан для всех товарных рынков: вес работает только при
    # чувствительности компании к фактору, то есть по её отрасли.
    "commercial_director": {"consumer_demand": 1.6, "inflation": 1.3, "fx": 1.2},
    "procurement_head": {"oil_fuel": 1.5, "metals": 1.5, "agro_food": 1.5, "energy": 1.5,
                         "fx": 1.4, "trade_sanctions": 1.4, "logistics": 1.2},
    "logistics_head": {"logistics": 1.8, "oil_fuel": 1.4, "trade_sanctions": 1.2},
    "foreign_trade_head": {"trade_sanctions": 1.8, "fx": 1.6, "logistics": 1.3},
    "hr_director": {"labor_market": 2.0, "tax_regulation": 1.3, "inflation": 1.2},
}


# Множители ролей — стартовые значения спецификации; откалиброванная степень усиливает их: m → m^1,5
# (rank_lab на rank-20261026-122857 (rank-v6), 26.10.2026). Как ROLE_WEIGHT_POWER в internal/taxonomy.
ROLE_WEIGHT_POWER = 1.5


def role_weight(role: str, factor: str) -> float:
    return ROLE_FACTOR_WEIGHT.get(canonical_role(role), {}).get(factor, 1.0) ** ROLE_WEIGHT_POWER


EVENT_TYPES = [
    "monetary_policy", "fx", "prices", "commodity_prices", "regulation", "tax", "trade", "tariffs",
    "demand", "industry", "corporate", "budget", "labor", "markets", "other",
]

ENTITY_TYPES = ["company", "regulator", "government", "country", "person", "commodity", "index"]

OKVED_SECTIONS = {
    "A": "сельское, лесное хозяйство, рыболовство",
    "B": "добыча полезных ископаемых",
    "C": "обрабатывающие производства",
    "D": "электроэнергия, газ, пар",
    "E": "водоснабжение, отходы",
    "F": "строительство",
    "G": "оптовая и розничная торговля, ремонт автотранспорта",
    "H": "транспортировка и хранение",
    "I": "гостиницы и общепит",
    "J": "информация и связь",
    "K": "финансы и страхование",
    "L": "операции с недвижимостью",
    "M": "профессиональная, научная и техническая деятельность",
    "N": "административная деятельность",
    "O": "госуправление, оборона, соцобеспечение",
    "P": "образование",
    "Q": "здравоохранение и социальные услуги",
    "R": "культура, спорт, досуг",
    "S": "прочие услуги",
    "T": "домашние хозяйства",
    "U": "экстерриториальные организации",
}

# Раздел ОКВЭД по классу (две первые цифры кода).
_SECTION_RANGES = [
    ("A", 1, 3), ("B", 5, 9), ("C", 10, 33), ("D", 35, 35), ("E", 36, 39), ("F", 41, 43), ("G", 45, 47),
    ("H", 49, 53), ("I", 55, 56), ("J", 58, 63), ("K", 64, 66), ("L", 68, 68), ("M", 69, 75), ("N", 77, 82),
    ("O", 84, 84), ("P", 85, 85), ("Q", 86, 88), ("R", 90, 93), ("S", 94, 96), ("T", 97, 98), ("U", 99, 99),
]


def section_of(division: int) -> str | None:
    for section, lo, hi in _SECTION_RANGES:
        if lo <= division <= hi:
            return section
    return None


# Страны в написании ФТС: только с ними совпадёт fts_countries профиля.
FTS_COUNTRIES = [
    line.strip() for line in (Path(__file__).parent / "fts_countries.txt").read_text(encoding="utf-8").splitlines()
    if line.strip()
]

# Частые варианты названий, которые модель пишет иначе, чем ФТС.
COUNTRY_ALIASES = {
    "КНР": "КИТАЙ", "ТУРЕЦКАЯ РЕСПУБЛИКА": "ТУРЦИЯ", "ОБЪЕДИНЕННЫЕ АРАБСКИЕ ЭМИРАТЫ": "ОАЭ",
    "ОБЪЕДИНЁННЫЕ АРАБСКИЕ ЭМИРАТЫ": "ОАЭ", "ЭМИРАТЫ": "ОАЭ", "БЕЛОРУССИЯ": "БЕЛАРУСЬ",
    "РЕСПУБЛИКА КОРЕЯ": "ЮЖНАЯ КОРЕЯ", "КОРЕЯ": "ЮЖНАЯ КОРЕЯ", "КОРЕЯ, РЕСПУБЛИКА": "ЮЖНАЯ КОРЕЯ",
    "КИРГИЗСТАН": "КИРГИЗИЯ", "КЫРГЫЗСТАН": "КИРГИЗИЯ", "СОЕДИНЕННЫЕ ШТАТЫ": "США", "АМЕРИКА": "США",
    "БРИТАНИЯ": "ВЕЛИКОБРИТАНИЯ", "СОЕДИНЕННОЕ КОРОЛЕВСТВО": "ВЕЛИКОБРИТАНИЯ", "МОЛДАВИЯ": "МОЛДОВА",
    "ГОЛЛАНДИЯ": "НИДЕРЛАНДЫ", "САУДОВСКАЯ АРАВИЯ": "САУДОВСКАЯ АРАВИЯ", "ЮАР": "ЮЖНАЯ АФРИКА",
}
