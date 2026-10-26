"""Профили компаний для бенчмарка в формате main: признаки с основанием (basis) и флагом общего фактора (generic).

Стенд на 25.10.2026 хранит профили в прежнем формате, без basis и generic. Бенчмарк v3 пересчитывает
чувствительность (exposures) и текст профиля (Text) из сырых признаков той же выгрузки — порт exposures() и Text()
из internal/profile/profile.go (fd7dfda): при изменении там нужно поменять и здесь. Остальные признаки
(контрагенты, доли платежей, группа) берутся из выгрузки без изменений.

python -m scripts.bench_profiles <x_profiles.json> <выход.json> [company_id ...]
"""
import hashlib
import json
import sys

from app.taxonomy import FACTOR_TITLE

# taxonomy.okvedFactors: префикс кода ОКВЭД → отраслевой фактор.
OKVED_FACTORS = [
    ("06", "oil_fuel"), ("09.1", "oil_fuel"), ("19", "oil_fuel"), ("46.71", "oil_fuel"), ("47.3", "oil_fuel"),
    ("49.5", "oil_fuel"), ("07", "metals"), ("24", "metals"), ("25", "metals"), ("46.72", "metals"),
    ("01", "agro_food"), ("03", "agro_food"), ("10", "agro_food"), ("11", "agro_food"), ("46.2", "agro_food"),
    ("46.3", "agro_food"), ("46.17", "agro_food"), ("05", "energy"), ("35", "energy"), ("36", "energy"),
    ("23", "construction"), ("41", "construction"), ("42", "construction"), ("43", "construction"),
    ("46.73", "construction"), ("68", "real_estate"), ("45", "consumer_demand"), ("47", "consumer_demand"),
    ("55", "consumer_demand"), ("56", "consumer_demand"), ("13", "consumer_demand"), ("14", "consumer_demand"),
    ("49", "logistics"), ("50", "logistics"), ("51", "logistics"), ("52", "logistics"), ("53", "logistics"),
    ("64", "finance"), ("65", "finance"), ("66", "finance"), ("42.1", "budget_gov"), ("84", "budget_gov"),
]
PRODUCT_TITLES = {"loan": "кредиты", "deposit": "депозиты", "leasing": "лизинг", "guarantee": "банковские гарантии",
                  "factoring": "факторинг", "salary_project": "зарплатный проект",
                  "rko": "расчётно-кассовое обслуживание"}
PRODUCT_EXPOSURE = {
    "loan": ("key_rate", 0.8, "есть отметка о кредитных продуктах; сумма, ставка и сроки долга в данных не указаны"),
    "leasing": ("key_rate", 0.4, "есть отметка о лизинге; предмет лизинга и зависимость платежей от ставки "
                                 "в данных не указаны"),
    "factoring": ("key_rate", 0.3, "есть отметка о факторинге; объём и условия в данных не указаны"),
    "deposit": ("key_rate", 0.3, "есть отметка о депозитах; размер размещённых средств в данных не указан"),
    "salary_project": ("labor_market", 0.4, "есть отметка о зарплатном проекте; состав и расходы на персонал "
                                            "в данных не указаны"),
}

# taxonomy.CountryCurrency: страна ФТС → предполагаемая валюта расчётов; "" — рубли. Страны вне таблицы валюты
# не дают (раньше — доллар). При изменении в Go поменять и здесь.
COUNTRY_CURRENCY = {
    "КИТАЙ": "CNY", "ГОНКОНГ": "CNY", "МАКАО": "CNY", "ТАЙВАНЬ": "TWD", "ТУРЦИЯ": "TRY", "ОАЭ": "AED",
    "ИНДИЯ": "INR", "КАЗАХСТАН": "KZT", "УЗБЕКИСТАН": "UZS", "КИРГИЗИЯ": "KGS", "БЕЛАРУСЬ": "BYN",
    "БЕЛОРУССИЯ": "BYN", "АРМЕНИЯ": "AMD", "ТАДЖИКИСТАН": "TJS", "АЗЕРБАЙДЖАН": "AZN", "ГРУЗИЯ": "GEL",
    "МОНГОЛИЯ": "MNT", "ТУРКМЕНИСТАН": "TMT", "МОЛДОВА": "MDL", "АБХАЗИЯ": "", "ЮЖНАЯ ОСЕТИЯ": "", "США": "USD",
    "ВЕЛИКОБРИТАНИЯ": "GBP", "ЯПОНИЯ": "JPY", "КОРЕЯ, РЕСПУБЛИКА": "KRW", "ЮЖНАЯ КОРЕЯ": "KRW",
    "СЕВЕРНАЯ КОРЕЯ": "KPW", "КАНАДА": "CAD", "АВСТРАЛИЯ": "AUD", "ШВЕЙЦАРИЯ": "CHF", "ЛИХТЕНШТЕЙН": "CHF",
    "НОРВЕГИЯ": "NOK", "СЕРБИЯ": "RSD", "БОСНИЯ И ГЕРЦЕГОВИНА": "BAM", "СЕВЕРНАЯ МАКЕДОНИЯ": "MKD",
    "ГЕРМАНИЯ": "EUR", "ИТАЛИЯ": "EUR", "ФРАНЦИЯ": "EUR", "ИСПАНИЯ": "EUR", "НИДЕРЛАНДЫ": "EUR", "ЛАТВИЯ": "EUR",
    "ЛИТВА": "EUR", "ЭСТОНИЯ": "EUR", "ФИНЛЯНДИЯ": "EUR", "АВСТРИЯ": "EUR", "БЕЛЬГИЯ": "EUR", "ПОЛЬША": "EUR",
    "ЧЕХИЯ": "EUR", "СЛОВАКИЯ": "EUR", "ГРЕЦИЯ": "EUR", "КИПР": "EUR", "ДАНИЯ": "EUR", "БОЛГАРИЯ": "EUR",
    "ВЕНГРИЯ": "EUR", "СЛОВЕНИЯ": "EUR", "ПОРТУГАЛИЯ": "EUR", "ШВЕЦИЯ": "EUR", "РУМЫНИЯ": "EUR", "ХОРВАТИЯ": "EUR",
    "ИРЛАНДИЯ": "EUR", "ЛЮКСЕМБУРГ": "EUR", "АНДОРРА": "EUR", "САН-МАРИНО": "EUR", "ВЬЕТНАМ": "VND",
    "ТАИЛАНД": "THB", "МАЛАЙЗИЯ": "MYR", "ИНДОНЕЗИЯ": "IDR", "СИНГАПУР": "SGD", "ФИЛИППИНЫ": "PHP", "МЬЯНМА": "MMK",
    "ЛАОС": "LAK", "КАМБОДЖА": "KHR", "БАНГЛАДЕШ": "BDT", "ПАКИСТАН": "PKR", "ШРИ-ЛАНКА": "LKR", "НЕПАЛ": "NPR",
    "БУТАН": "BTN", "МАЛЬДИВЫ": "MVR", "АФГАНИСТАН": "AFN", "ИРАН": "IRR", "ИРАК": "IQD", "ИЗРАИЛЬ": "ILS",
    "ЛИВАН": "LBP", "ИОРДАНИЯ": "JOD", "САУДОВСКАЯ АРАВИЯ": "SAR", "КАТАР": "QAR", "КУВЕЙТ": "KWD", "БАХРЕЙН": "BHD",
    "ОМАН": "OMR", "ЙЕМЕН": "YER", "ЕГИПЕТ": "EGP", "ЛИВИЯ": "LYD", "ТУНИС": "TND", "АЛЖИР": "DZD", "МАРОККО": "MAD",
    "ЭФИОПИЯ": "ETB", "КЕНИЯ": "KES", "ТАНЗАНИЯ": "TZS", "УГАНДА": "UGX", "РУАНДА": "RWF", "ЗАМБИЯ": "ZMW",
    "НАМИБИЯ": "NAD", "ЮЖНАЯ АФРИКА": "ZAR", "НИГЕРИЯ": "NGN", "ГАНА": "GHS", "ГВИНЕЯ": "GNF", "ДЖИБУТИ": "DJF",
    "СЕЙШЕЛЫ": "SCR", "МАЛИ": "XOF", "НИГЕР": "XOF", "СЕНЕГАЛ": "XOF", "БУРКИНА-ФАСО": "XOF", "КОТ Д'ИВУАР": "XOF",
    "КАМЕРУН": "XAF", "ГАБОН": "XAF", "КОНГО": "XAF", "БРАЗИЛИЯ": "BRL", "АРГЕНТИНА": "ARS", "ЧИЛИ": "CLP",
    "ПЕРУ": "PEN", "КОЛУМБИЯ": "COP", "ЭКВАДОР": "USD", "БОЛИВИЯ": "BOB", "ПАРАГВАЙ": "PYG", "УРУГВАЙ": "UYU",
    "МЕКСИКА": "MXN", "КОСТА-РИКА": "CRC", "ПАНАМА": "USD", "ОСТРОВА КАЙМАН": "KYD", "МАРШАЛЛОВЫ ОСТРОВА": "USD",
}


def currencies(countries: list[str]) -> list[str]:
    """taxonomy.Currencies: валюты без повторов, страны вне таблицы и рубли пропускаются."""
    out = []
    for c in countries:
        if (cur := COUNTRY_CURRENCY.get(c, "")) and cur not in out:
            out.append(cur)
    return out


def okved_factors(code: str) -> list[str]:
    out = []
    for prefix, factor in OKVED_FACTORS:
        if code.startswith(prefix) and factor not in out:
            out.append(factor)
    return out


def exposures(f: dict) -> list[dict]:
    """Порт profile.exposures: каждой причине — признак-основание; generic — только общие причины."""
    acc: dict[str, dict] = {}

    def add(factor: str, w: float, basis: str, reason: str) -> None:
        e = acc.setdefault(factor, {"factor": factor, "weight": 0.0, "reasons": [], "basis": []})
        e["weight"] = min(1.0, e["weight"] + w)
        e["reasons"].append(reason)
        e["basis"].append(basis)

    for factor in okved_factors(f.get("okved_code") or ""):
        add(factor, 1, "okved", "основной вид деятельности: " + (f.get("okved_name") or ""))
    for p in sorted(f.get("products") or []):
        if p in PRODUCT_EXPOSURE:
            factor, w, reason = PRODUCT_EXPOSURE[p]
            add(factor, w, "product", reason)
    fts = f.get("fts_countries") or []
    if fts:
        countries = ", ".join(fts)
        add("fx", 0.9, "fts", "страны внешней торговли по ФТС: " + countries
            + "; направление торговли и валюта расчётов в данных не указаны")
        add("trade_sanctions", 0.7, "fts", "внешнеторговая связь по данным ФТС: " + countries)
        add("logistics", 0.3, "fts", "внешнеторговая связь по данным ФТС; способ и маршрут доставки в данных не указаны")
        add("tax_regulation", 0.3, "fts", "внешнеторговая связь по данным ФТС: возможны таможенные требования")
    section = f.get("okved_section")
    if section == "G":
        add("inflation", 0.4, "okved", "торговля: цены закупки и продажи")
    if section in ("F", "L"):
        add("key_rate", 0.4, "okved", "строительство и операции с недвижимостью: стоимость финансирования отрасли "
                                      "зависит от ставки")
    for s, share in (f.get("sender_sections") or {}).items():
        if s == "O" and share > 0.1:
            add("budget_gov", 0.6, "payments", f"отправители платежей из госсектора — {share * 100:.0f}% поступлений")
    if (f.get("top_sender_share") or 0) > 0.3:
        add("finance", 0.2, "payments", f"доля поступлений от одного отправителя — {f['top_sender_share'] * 100:.0f}%")
    if f.get("workers") in ("Более 251", "101-250"):
        add("labor_market", 0.3, "staff", "численность по ФНС: категория «" + f["workers"] + "»")
    add("tax_regulation", 0.3, "generic", "налоги и регулирование касаются любой компании")
    add("inflation", 0.2, "generic", "инфляция влияет на издержки любой компании")

    out = []
    for e in acc.values():
        if all(b == "generic" for b in e["basis"]):
            e["generic"] = True
        out.append(e)
    out.sort(key=lambda e: (-e["weight"], e["factor"]))
    return out


def counterparty_names(cs: list[dict]) -> str:
    names = []
    for c in (cs or [])[:3]:
        if c.get("okved_name") and c["okved_name"] not in names:
            names.append(c["okved_name"])
    return "; ".join(names)


def text(f: dict) -> str:
    """Порт profile.Text: описание компании для эмбеддинга и промптов."""
    parts = [f"Компания: {f.get('okved_name', '')} (ОКВЭД {f.get('okved_code', '')}, "
             f"отрасль: {f.get('okved_section_name', '')}). "]
    if (f.get("revenue_rub") or 0) > 0:
        parts.append(f"Годовая выручка {f['revenue_rub'] / 1e9:.1f} млрд руб. ")
    if f.get("region"):
        parts.append(f"Регион: {f['region']}. ")
    if f.get("products"):
        parts.append("Продукты банка: " + ", ".join(PRODUCT_TITLES.get(p, p) for p in f["products"]) + ". ")
    if f.get("fts_countries"):
        parts.append(f"Страны внешней торговли по ФТС: {', '.join(f['fts_countries'])} (направление и валюта не указаны). ")
    if names := counterparty_names(f.get("payment_recipients")):
        parts.append(f"Основные получатели платежей: {names}. ")
    if names := counterparty_names(f.get("payment_senders")):
        parts.append(f"Основные отправители платежей: {names}. ")
    factors = [FACTOR_TITLE.get(e["factor"], e["factor"]) for e in f.get("exposures") or [] if e["weight"] >= 0.5]
    if factors:
        parts.append(f"Чувствительна к факторам: {', '.join(factors)}.")
    return "".join(parts).strip()


def convert(p: dict) -> dict:
    """Профиль выгрузки стенда → профиль формата main: exposures и text пересчитаны, hash — от новых признаков."""
    f = p["features"] if isinstance(p["features"], dict) else json.loads(p["features"])
    f = {**f, "products": sorted(f.get("products") or [])}
    f["assumed_currencies"] = currencies(f.get("fts_countries") or [])
    f["exposures"] = exposures(f)
    raw = json.dumps(f, ensure_ascii=False, sort_keys=True).encode()
    return {"company_id": p["company_id"], "hash": "b3" + hashlib.sha256(raw).hexdigest()[:14], "text": text(f),
            "features": f, "profile_format": "main-fd7dfda"}


def _self_check() -> None:
    """Те же утверждения, что TestExposuresStayWithinData в internal/profile/profile_test.go."""
    f = {"okved_code": "46.71.2", "okved_name": "Торговля оптовая моторным топливом", "okved_section": "G",
         "products": ["leasing", "loan"], "fts_countries": ["ГРУЗИЯ"], "assumed_currencies": ["GEL"]}
    by = {e["factor"]: e for e in exposures(f)}
    for e in by.values():
        assert len(e["basis"]) == len(e["reasons"]), e
        for r in e["reasons"]:
            for banned in ("предположительно", "GEL", "импорт", "платежи зависят", "определяет стоимость долга"):
                assert banned not in r, (e["factor"], r)
    assert not by["key_rate"].get("generic") and by["key_rate"]["basis"] == ["product", "product"], by["key_rate"]
    assert not by["fx"].get("generic") and by["fx"]["basis"] == ["fts"], by["fx"]
    assert not by["tax_regulation"].get("generic"), by["tax_regulation"]
    assert currencies(["ЕГИПЕТ", "АТЛАНТИДА", "ДАНИЯ", "ПОЛЬША", "АБХАЗИЯ"]) == ["EGP", "EUR"]
    soft = {e["factor"]: e for e in exposures({"okved_code": "62.01", "okved_section": "J"})}
    assert soft["tax_regulation"].get("generic"), soft["tax_regulation"]


if __name__ == "__main__":
    _self_check()
    src, dst, *ids = sys.argv[1:]
    rows = json.loads(open(src, encoding="utf-8").read())
    out = [convert(p) for p in rows if not ids or p["company_id"] in ids]
    open(dst, "w", encoding="utf-8").write(json.dumps(out, ensure_ascii=False, indent=1))
    print(f"профилей: {len(out)} → {dst}")
