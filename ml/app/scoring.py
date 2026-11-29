"""Скоринг новости для компании и роли — объяснимые компоненты без обучения.

Сначала связь события с компанией (link: direct, conditional, none — разделы 7.1 и 8 спецификации), потом роль:
ролевой множитель усиливает только факторы, у которых есть основание в признаках компании. Компоненты и веса — как
в internal/mlstub/scoring (Go), кроме нормировки semantic (у bge-m3 другой диапазон косинуса, границы — в конфиге)
и трёх уточнений связи:
- признак ФТС связывает компанию с событием, только если страна события есть в её ФТС (прямая связь) или событие
  без стран касается внешнеторгового канала (условная: направление, товар и валюта неизвестны);
- общий фактор («налоги касаются любой компании») считается только на общероссийском событии — без стран и вне
  чужого рынка — и тогда с множителем роли: главбух видит изменение НДС у любой компании;
- «узкое» событие — только по рынкам разметки rank-v5: разделы ОКВЭД старой разметки стоят почти у всех новостей.
Разложение уходит в breakdown — из него строится блок «почему вам».
"""

import math
from dataclasses import dataclass
from datetime import date, datetime, timedelta

from .markets import MARKETS, market_matches
from .taxonomy import _SECTION_RANGES, FACTOR_TITLE, canonical_role, role_weight

# Веса компонент (фактор, отрасль, география, близость): казначею и финдиректору важнее макрофакторы,
# гендиректору и собственнику — своя отрасль. Новые роли — как в Go (internal/mlstub/scoring).
DEFAULT_WEIGHTS = (0.40, 0.25, 0.15, 0.20)
ROLE_WEIGHTS = {
    "treasurer": (0.55, 0.10, 0.15, 0.20),
    "cfo": (0.45, 0.20, 0.15, 0.20),
    "chief_accountant": (0.60, 0.10, 0.10, 0.20),
    "ceo": (0.30, 0.35, 0.15, 0.20),
    "owner": (0.30, 0.35, 0.15, 0.20),
    "commercial_director": (0.35, 0.35, 0.10, 0.20),
    "procurement_head": (0.45, 0.20, 0.15, 0.20),
    "logistics_head": (0.45, 0.15, 0.20, 0.20),
    "foreign_trade_head": (0.40, 0.10, 0.30, 0.20),
    "hr_director": (0.50, 0.15, 0.05, 0.30),
}

MIN_SCORE = 0.15  # порог попадания в ленту; 0,22 → 0,15 вместе с разметкой rank-v6 (rank_lab на rank-20261026-122857 (rank-v6), 26.10.2026)
# Свежесть: полураспад 96 ч; первую неделю не ниже 0,7, затем нижняя граница плавно опускается до 0,5 к 30 дням —
# поздно загруженный старый материал не выглядит свежим (контракт K13). Эксперимент на замороженных ответах модели
# (scripts/rank_lab.py, 26.10): полураспад 48 ч и граница 0,5 давали nDCG@5 0,443 на основной части эталона, этот
# вариант — 0,472.
RECENCY_HALF_LIFE_H = 96.0
RECENCY_FLOOR = 0.7
RECENCY_OLD_FLOOR = 0.5
RECENCY_FLOOR_FROM_H, RECENCY_FLOOR_TO_H = 7 * 24.0, 30 * 24.0
# Изменение, которое ещё не вступило в силу или вступило недавно, не затухает по дате публикации: окно подготовки
# открыто (раздел 7.1). Старый материал, загруженный поздно, по-прежнему затухает — по дате публикации.
UPCOMING_RECENCY = 0.9
UPCOMING_AFTER = timedelta(days=14)

# Вклад признаков ФТС и общих причин в чувствительность компании — как в internal/profile/profile.go (exposures);
# тест сверяет с Go-файлом. Остальная часть веса фактора — предметные основания: ОКВЭД, продукты, платежи, персонал.
FTS_WEIGHT = {"fx": 0.9, "trade_sanctions": 0.7, "logistics": 0.3, "tax_regulation": 0.3}
GENERIC_WEIGHT = {"tax_regulation": 0.3, "inflation": 0.2}
SUBJECT_BASIS = ("okved", "product", "payments", "staff")
FTS_UNKNOWN = {
    "fx": "валюта расчётов в данных не указана: связь есть, если расчёты идут в иностранной валюте",
    "tax_regulation": "товары и направление внешней торговли в данных не указаны: связь есть, "
                      "если требования касаются ваших поставок",
}
FTS_UNKNOWN_DEFAULT = "направление внешней торговли, товар и маршрут в данных не указаны"
TRADE_EVENT_TYPES = ("trade", "tariffs")
# Неотъемлемый ресурс основной деятельности (рубрика разметки, основание activity_input): топливо для перевозчика
# и для тепло- и электрогенерации. В профиле (internal/profile) такой чувствительности пока нет — со ссылкой на ОКВЭД.
ACTIVITY_INPUTS = {"oil_fuel": ("49.3", "49.4", "50", "51", "35.1", "35.3")}
ACTIVITY_INPUT_WEIGHT = 0.6
# Существенное общероссийское событие (налоги, регулирование) остаётся в ленте при любой роли (раздел 7.2).
COMPANY_WIDE_IMPORTANCE = 0.7  # 0,8 → 0,7 вместе с rank-v6: шкала важности v6 строже (rank_lab на rank-20261026-122857 (rank-v6), 26.10.2026)

# Устройство скоринга — переключатели (rank_lab подменяет их на замороженных ответах; значения по умолчанию —
# поведение до эксперимента 26.10).
# Решение ЦБ по ставке (monetary_policy, ставка — главный фактор, важность не ниже COMPANY_WIDE_IMPORTANCE) — событие
# для всей компании: с кредитами связь прямая (по продукту), без них — условная, через спрос и стоимость
# финансирования (рубрика связей, правило 1).
CB_DECISION_COMPANY_WIDE = True  # rank_lab 26.10: main 0,625→0,643, holdout без изменений, охват «важно всей компании» 0,63→1,0
CB_UNKNOWN = "кредитов и лизинга в данных нет: ставка влияет через спрос и стоимость нового финансирования"
# Балл фактора: "half" — сумма весов пополам; "main" — главный (самый весомый) фактор плюс половина остальных:
# одиночное сильное событие не упирается в 0,5.
FACTOR_NORM = "half"  # "main" проверено 26.10: прирост только с порогом 0,22 и ниже holdout — не включено
# Макрофакторы зарубежного события (ставка, инфляция, рынок труда другой страны) — не через собственные признаки
# компании (её кредиты и штат — в России), а только через страну ФТС.
FOREIGN_MACRO_SUBJECT = True  # False проверено 26.10: main +0,02, holdout 0,638→0,51 — отклонено
FOREIGN_MACRO = ("key_rate", "inflation", "labor_market")
# Сигнал ЦБ без решения (monetary_policy, важность ниже порога решения): предметная связь по ставке — условная
# и с весом CB_SIGNAL_WEIGHT (рубрика связей, правило 1: «оценки на ступень ниже, чем у решения»). 1.0 — выключено.
CB_SIGNAL_WEIGHT = 0.5  # rank_lab 26.10 (вместе с решением ЦБ): точность 0,522→0,556, шум 0,273→0,255
CB_SIGNAL_UNKNOWN = "решение по ставке ещё не принято"

# Общие факторы (налоги, инфляция — «касаются любой компании») и «узкое» событие чужого рынка.
# off — как раньше: markets-тег без совпадения с компанией гасит generic.
# or — markets-тег не гасит generic, если geography доказывает federal/not_applicable охват;
# fed — спасает только доказанный federal. scope limited/unknown — подавление остаётся.
GENERIC_SCOPE = "off"  # rank_lab B-эксперимент 28.11: проверка на frozen rank-v7.2-geo


@dataclass
class ScoreInput:
    enrichment: dict
    semantic: float  # косинус эмбеддингов новости и профиля
    trust: float
    published_at: datetime


@dataclass
class SemanticRange:
    """Косинус ниже low — 0, выше high — 1."""
    low: float
    high: float


def clamp(x: float) -> float:
    return max(0.0, min(1.0, x))


def rnd(x: float) -> float:
    return math.floor(x * 1000 + 0.5) / 1000


def recency_of(age_h: float) -> float:
    """Свежесть по возрасту публикации в часах: 1 сразу после публикации, к нижней границе — по полураспаду."""
    k = min(1.0, max(0.0, (age_h - RECENCY_FLOOR_FROM_H) / (RECENCY_FLOOR_TO_H - RECENCY_FLOOR_FROM_H)))
    floor = RECENCY_FLOOR + (RECENCY_OLD_FLOOR - RECENCY_FLOOR) * k
    return floor + (1 - floor) * math.pow(0.5, age_h / RECENCY_HALF_LIFE_H)


def position_weight(i: int) -> float:
    return 1.0 if i == 0 else 0.7 if i == 1 else 0.4


class Link:
    """Основания связи события с компанией. Предметное основание сильнее условного: если есть хотя бы одно, связь
    direct, а неизвестные условия условных оснований всё равно показываются."""

    def __init__(self):
        self.direct_found = self.conditional_found = False
        self.basis: list[str] = []
        self.unknowns: list[str] = []

    def direct(self, basis: str) -> None:
        self.direct_found = True
        if basis and basis not in self.basis:
            self.basis.append(basis)

    def conditional(self, basis: str, unknown: str) -> None:
        self.conditional_found = True
        if basis not in self.basis:
            self.basis.append(basis)
        if unknown not in self.unknowns:
            self.unknowns.append(unknown)

    def state(self) -> str:
        return "direct" if self.direct_found else "conditional" if self.conditional_found else "none"


def exposure_parts(x: dict) -> tuple[float, float, float]:
    """Вес фактора по основаниям: предметные (ОКВЭД, продукты, платежи, персонал), ФТС, общие.
    Профиль без basis (старый формат) — весь вес предметный."""
    factor, weight, basis = x["factor"], float(x.get("weight") or 0), x.get("basis") or []
    if not basis:
        return weight, 0.0, 0.0
    fts = FTS_WEIGHT.get(factor, 0.0) if "fts" in basis else 0.0
    generic = GENERIC_WEIGHT.get(factor, 0.0) if "generic" in basis else 0.0
    subject = max(0.0, weight - fts - generic) if any(b in SUBJECT_BASIS for b in basis) else 0.0
    return subject, fts, generic


def effective_date(e: dict) -> date | None:
    """Дата вступления изменения в силу из разметки (rank-v6), если она есть."""
    try:
        return date.fromisoformat(e.get("effective_date") or "")
    except (TypeError, ValueError):
        return None


def whole_sections(markets: list[str]) -> set[str]:
    """Разделы ОКВЭД, целиком занятые рынками события. Контрагенты и группа известны только по разделу: для
    события на рынке раздел совпадает предметно, только если рынок занимает его весь (финансы — K, общепит — I)."""
    divisions = {int(p) for m in markets for p in MARKETS.get(m, ("", ()))[1] if len(p) == 2}
    return {sec for sec, lo, hi in _SECTION_RANGES if all(d in divisions for d in range(lo, hi + 1))}


def activity_input(okved_code: str, factor: str) -> bool:
    return any((okved_code or "").startswith(p) for p in ACTIVITY_INPUTS.get(factor, ()))


def score(inp: ScoreInput, f: dict, role: str, now: datetime, sem: SemanticRange) -> tuple[dict, bool]:
    """Возвращает breakdown и признак попадания в ленту: есть связь с компанией (link не none) и скор выше порога.
    Существенное общероссийское событие проходит порог при любой роли."""
    e = inp.enrichment
    role = canonical_role(role)
    matched, reasons = [], []
    link = Link()
    markets = e.get("markets")
    countries = e.get("countries") or []
    fts = f.get("fts_countries") or []
    fts_hit = next((c for c in countries if c in fts), None)
    own_markets = market_matches(f.get("okved_code", ""), markets) if markets else []
    narrow_foreign = bool(markets) and not own_markets  # узкое событие чужого рынка
    trade_event = e.get("event_type") in TRADE_EVENT_TYPES or "trade_sanctions" in (e.get("factors") or [])
    domestic = not countries  # классификатор пишет только иностранные государства
    company_wide = False
    factors = e.get("factors") or []
    importance_raw = float(e.get("importance") or 0)
    monetary = e.get("event_type") == "monetary_policy" and domestic
    cb_decision = monetary and bool(factors) and factors[0] == "key_rate" and importance_raw >= COMPANY_WIDE_IMPORTANCE
    cb_signal = monetary and not cb_decision and CB_SIGNAL_WEIGHT < 1.0

    exposure = {x["factor"]: x for x in f.get("exposures") or []}
    factor_sum = 0.0
    for i, factor in enumerate(e.get("factors") or []):
        x = exposure.get(factor) or {"factor": factor, "weight": 0, "reasons": [], "basis": ["none"]}
        subject, fts_w, generic_w = exposure_parts(x)
        if subject == 0 and activity_input(f.get("okved_code", ""), factor):
            reason = f"{FACTOR_TITLE.get(factor, factor)} — ресурс основной деятельности: {f.get('okved_name', '')}"
            x = {**x, "weight": ACTIVITY_INPUT_WEIGHT, "reasons": [reason] + list(x.get("reasons") or []),
                 "basis": ["okved"] + list(x.get("basis") or []), "ref": "feature:okved"}
            subject = ACTIVITY_INPUT_WEIGHT
        fts_on = fts_w > 0 and (fts_hit is not None or (domestic and (factor != "tax_regulation" or trade_event)))
        scope = ((e.get("geography") or {}).get("scope")) if GENERIC_SCOPE != "off" else None
        scope_rescues = (GENERIC_SCOPE == "or" and scope in ("federal", "not_applicable")) \
            or (GENERIC_SCOPE == "fed" and scope == "federal")
        generic_on = generic_w > 0 and domestic and (not narrow_foreign or scope_rescues)
        basis = x.get("basis") or [None] * len(x.get("reasons") or [])
        kept = [r for b, r in zip(basis, x.get("reasons") or [])
                if b is None or b in SUBJECT_BASIS or (b == "fts" and fts_on) or (b == "generic" and generic_on)]
        counted = 0.0
        if subject > 0 and not FOREIGN_MACRO_SUBJECT and not domestic and factor in FOREIGN_MACRO:
            subject = 0.0  # макрособытие другой страны: собственные кредиты и штат компании — в России
            kept = [r for b, r in zip(basis, x.get("reasons") or []) if b not in SUBJECT_BASIS and b is not None
                    and ((b == "fts" and fts_on) or (b == "generic" and generic_on))]
        if subject > 0 and cb_signal and factor == "key_rate":
            counted += subject * CB_SIGNAL_WEIGHT
            link.conditional(next((r for b, r in zip(basis, x.get("reasons") or [])
                                   if b is None or b in SUBJECT_BASIS), FACTOR_TITLE.get(factor, factor)),
                             CB_SIGNAL_UNKNOWN)
        elif subject > 0:
            counted += subject
            link.direct(next((r for b, r in zip(basis, x.get("reasons") or []) if b is None or b in SUBJECT_BASIS),
                             FACTOR_TITLE.get(factor, factor)))
        if fts_on:
            counted += fts_w
            if fts_hit is not None:
                link.direct("страна внешней торговли по ФТС: " + fts_hit)
            else:
                link.conditional("внешнеторговая связь по данным ФТС: " + ", ".join(fts),
                                 FTS_UNKNOWN.get(factor, FTS_UNKNOWN_DEFAULT))
        if generic_on:
            counted += generic_w
            link.direct("событие касается всех компаний: " + FACTOR_TITLE.get(factor, factor))
            if i == 0 and float(e.get("importance") or 0) >= COMPANY_WIDE_IMPORTANCE:
                company_wide = True
        if counted <= 0:
            continue
        # Факторы упорядочены по значимости: главный первый, упомянутые вскользь весят меньше.
        w = min(1.0, counted) * role_weight(role, factor) * position_weight(i)
        factor_sum += w
        matched.append({
            "factor": factor,
            "title": FACTOR_TITLE.get(factor, factor),
            "weight": rnd(w),
            "reasons": kept,
            "ref": x.get("ref") or "feature:exposure." + factor,
        })
    if CB_DECISION_COMPANY_WIDE and cb_decision:
        company_wide = True
        if not link.direct_found:
            link.conditional("решение Банка России по ключевой ставке", CB_UNKNOWN)
    matched.sort(key=lambda m: -m["weight"])
    if FACTOR_NORM == "main" and matched:
        ws = [m["weight"] for m in matched]  # уже по убыванию
        factor_score = min(1.0, ws[0] + 0.5 * sum(ws[1:]))
    else:
        factor_score = min(1.0, factor_sum / 2)

    sector_score = 0.0
    sections = e.get("okved_sections") or []
    if markets is not None:
        # Разметка с рынками (rank-v5): совпадение по группе ОКВЭД компании, без широкого совпадения по разделу —
        # оно давало 0,7 рознице одежды за новость об «АвтоВАЗе» (оба в разделе G).
        if own_markets:
            sector_score = 1.0
            reasons.append(f"событие на рынке «{MARKETS[own_markets[0]][0]}»: ваш вид деятельности — "
                           f"{f.get('okved_name', '')}")
            link.direct("основной вид деятельности: " + f.get("okved_name", ""))
    elif f.get("okved_division") in (e.get("okved_divisions") or []):
        sector_score = 1.0
        reasons.append("событие касается вашей отрасли: " + f.get("okved_name", ""))
        link.direct("основной вид деятельности: " + f.get("okved_name", ""))
    elif f.get("okved_section") in sections:
        sector_score = 0.7
        reasons.append("событие касается вашего сектора: " + f.get("okved_section_name", ""))
        link.direct("сектор по ОКВЭД: " + f.get("okved_section_name", ""))
    if sector_score == 0:
        recipient = f.get("recipient_sections") or {}
        sender = f.get("sender_sections") or {}
        group = f.get("group_sections") or []
        # У контрагентов известен только раздел: для разметки с рынками считается раздел, целиком занятый рынком.
        # Иначе «получатели платежей из обрабатывающей промышленности» связали бы стройку с налогом на автомобили.
        for s in sections if markets is None else sorted(whole_sections(markets)):
            share = recipient.get(s, 0)
            if share >= 0.15:
                sector_score = max(sector_score, 0.5)
                reasons.append(f"затрагивает отрасль получателей ваших платежей ({share * 100:.0f}% платежей)")
                link.conditional(f"получатели платежей из этой отрасли — {share * 100:.0f}% платежей",
                                 "характер отношений с получателями платежей в данных не указан")
            share = sender.get(s, 0)
            if share >= 0.15:
                sector_score = max(sector_score, 0.5)
                reasons.append(f"затрагивает отрасль отправителей платежей вам ({share * 100:.0f}% поступлений)")
                link.conditional(f"отправители платежей из этой отрасли — {share * 100:.0f}% поступлений",
                                 "характер отношений с отправителями платежей в данных не указан")
            if s in group:
                sector_score = max(sector_score, 0.3)
                reasons.append("затрагивает отрасль компаний вашей группы")
                link.conditional("компании вашей группы работают в этой отрасли",
                                 "как событие в отрасли группы отражается на компании, в данных не указано")

    geo_score = 0.0
    if fts_hit is not None:
        geo_score = 1.0
        reasons.append("касается страны из ваших данных ФТС: " + fts_hit)
        link.direct("страна внешней торговли по ФТС: " + fts_hit)
    else:
        assumed = f.get("assumed_currencies") or []
        for c in e.get("currencies") or []:
            if c in assumed:
                # Валюта выведена из стран ФТС — гипотеза, а не признак компании: связь только условная.
                geo_score = 0.8
                reasons.append(f"в публикации упомянута {c}. По странам ФТС возможны расчёты в этой валюте. Проверьте валюту и сторону ближайшего платежа")
                link.conditional("валюта стран внешней торговли по ФТС: " + c,
                                 f"валюта расчётов в данных не указана: связь есть, если расчёты идут в {c}")
                break
    if company_wide:
        reasons.append("существенное событие для всех компаний: "
                       + FACTOR_TITLE.get((e.get("factors") or [""])[0], ""))

    semantic = clamp((inp.semantic - sem.low) / (sem.high - sem.low))

    wf, ws, wg, wsem = ROLE_WEIGHTS.get(role, DEFAULT_WEIGHTS)
    base = wf * factor_score + ws * sector_score + wg * geo_score + wsem * semantic
    importance = 0.6 + 0.4 * clamp(e.get("importance") or 0)
    trust = inp.trust or 1.0
    age_h = max(0.0, (now - inp.published_at).total_seconds() / 3600)
    recency = recency_of(age_h)  # старые важные события не исчезают совсем
    effective = effective_date(e)
    if effective and inp.published_at.date() <= effective and now.date() <= effective + UPCOMING_AFTER:
        recency = max(recency, UPCOMING_RECENCY)
        reasons.append(f"изменение вступает в силу {effective.strftime('%d.%m.%Y')}: время на подготовку ещё есть"
                       if now.date() < effective else f"изменение действует с {effective.strftime('%d.%m.%Y')}")

    # trust бывает до 1.2: без ограничения скор выйдет за 1, и backend отбросит строку.
    total = rnd(min(1.0, base * importance * trust * recency))
    state = link.state()
    if company_wide:
        total = max(total, MIN_SCORE)  # в ленте у любой роли, но не выше событий, связанных с ней предметно
    breakdown = {
        "score": total,
        "components": {
            "factor": rnd(factor_score), "sector": rnd(sector_score), "geo": rnd(geo_score),
            "semantic": rnd(semantic), "importance": rnd(importance), "trust": rnd(trust), "recency": rnd(recency),
        },
        "matched": matched,
        "reasons": reasons,
        "link": state,
    }
    if state != "none":
        breakdown["link_basis"] = link.basis
    if link.unknowns:
        breakdown["unknowns"] = link.unknowns
    return breakdown, state != "none" and total >= MIN_SCORE
