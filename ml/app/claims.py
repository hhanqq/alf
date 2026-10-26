"""Источники и проверка утверждений кодом — те же правила, что у backend (internal/api/insights.go, filterClaims).

Sources — реестр ссылок, которые агент реально получил из инструментов, с текстом источника: по нему
модель пишет черновик, по нему же LLM-проверка сверяет утверждения.
"""

import re

from .taxonomy import FACTOR_TITLE

KINDS = ("fact", "alfa_analytics", "model")
NEWS_BODY_CHARS = 40000  # текст новости в источнике разбора и чата; backend хранит до 20 000
NUMBER = re.compile(r"\d+(?:[.,]\d+)?")
PRODUCTS = ("loan", "deposit", "fx_hedge", "guarantee", "ved_support", "salary_project")
# Какие префиксы ссылок подтверждают тип утверждения; model подтверждает любая существующая ссылка.
KIND_PREFIXES = {"fact": ("news:", "market:", "counterparty:"), "alfa_analytics": ("chunk:", "forecast:")}
BLOCKS = ("what_happened", "why_it_matters", "risks", "opportunities", "actions", "bank_view")

PRODUCT_TITLES = {"loan": "кредиты", "deposit": "депозиты", "leasing": "лизинг", "guarantee": "банковские гарантии",
                  "factoring": "факторинг", "salary_project": "зарплатный проект", "rko": "расчётно-кассовое обслуживание"}
MARKET_TITLES = {"key_rate": "Ключевая ставка Банка России", "usd_rub": "Официальный курс доллара",
                 "eur_rub": "Официальный курс евро", "cny_rub": "Официальный курс юаня"}
FORECAST_TITLES = {  # как taxonomy.IndicatorTitle в backend
    "key_rate_eop": "ключевая ставка на конец года", "key_rate_avg": "средняя ключевая ставка за год",
    "cpi_dec_dec": "инфляция (дек./дек.)", "usd_rub_eop": "курс доллара на конец года",
    "cny_rub_eop": "курс юаня на конец года", "gdp_yoy": "рост ВВП", "investment_yoy": "динамика инвестиций",
    "consumption_yoy": "рост потребления", "imports_yoy": "рост импорта",
    "unemployment_eop": "безработица на конец года", "nominal_wages_yoy": "рост номинальных зарплат",
    "retail_yoy": "рост розничного оборота",
}


def num(v: float) -> str:
    return f"{v:g}".replace(".", ",")


MANUAL_NEWS_NOTE = "Сведения введены пользователем; внешняя проверка не выполнена."
RELATED_NEWS_NOTE = ("Связанные публикации найдены по смысловой близости. "
                     "Их совпадение по теме не подтверждает каждое утверждение основной новости.")


def unverified_news(n: dict) -> bool:
    """Распознаёт происхождение ввода, включая предупреждение старого ToolNews без отдельного флага."""
    if n.get("is_manual") is True or n.get("source_id") == "manual":
        return True
    if (n.get("enrichment") or {}).get("model") == "manual-input":
        return True
    if str(n.get("url") or "").startswith("urn:manual-event:"):
        return True
    provenance = n.get("provenance")
    if isinstance(provenance, dict):
        provenance = provenance.get("kind") or provenance.get("type")
    if provenance in ("manual", "manual-input", "user_input", "unverified"):
        return True
    text = "\n".join(str(n.get(k) or "") for k in ("title", "summary", "body", "source")).lower()
    return n.get("source") == "manual" or any(marker in text for marker in (
        "введены пользователем", "добавлен пользователем", "добавлено пользователем", "добавлено вами",
        "внешняя проверка не выполнена"))


class Sources:
    """Реестр ссылок запуска: ref → текст источника."""

    def __init__(self):
        self.text: dict[str, str] = {}
        self.stale: dict[str, str] = {}  # chunk ref → название устаревшего документа
        self.unverified: set[str] = set()
        self.related: set[str] = set()

    def add(self, ref: str, text: str) -> None:
        if ref:
            self.text[ref] = text

    def news(self, n: dict, *, related: bool = False) -> None:
        body = (n.get("body") or "").strip()
        parts = []
        if unverified_news(n):
            self.unverified.add(n["ref"])
            parts.append(MANUAL_NEWS_NOTE + " Рассматривайте описание как допущение пользователя, а не установленный факт.")
        if related:
            self.related.add(n["ref"])
            parts.append("Дополнительная публикация по теме. " + RELATED_NEWS_NOTE)
        metadata = "; ".join(str(n[k]) for k in ("source", "published_at") if n.get(k))
        if metadata:
            parts.append(metadata)
        if n["ref"] in self.unverified and (n.get("source_url") or n.get("url")):
            parts.append("Указанная пользователем ссылка не загружалась и сама по себе не подтверждает описание.")
        parts.extend([n.get("title") or "", n.get("summary") or "", body[:NEWS_BODY_CHARS]])
        self.add(n["ref"], "\n".join(p for p in parts if p))

    def profile(self, p: dict) -> None:
        f = p.get("features") or {}
        self.add("feature:profile", p.get("text") or "")
        self.add("feature:okved", f"ОКВЭД {f.get('okved_code', '')}: {f.get('okved_name', '')}; "
                                  f"раздел {f.get('okved_section', '')} — {f.get('okved_section_name', '')}")
        if f.get("products"):
            self.add("feature:products", "Продукты банка: " + ", ".join(PRODUCT_TITLES.get(x, x) for x in f["products"]))
        if f.get("fts_countries"):
            self.add("feature:fts_countries", "Страны внешней торговли по ФТС (без направления и валюты): "
                     + ", ".join(f["fts_countries"]))
        for e in f.get("exposures") or []:
            self.add(f"feature:exposure.{e['factor']}",
                     f"Чувствительность к фактору «{FACTOR_TITLE.get(e['factor'], e['factor'])}» "
                     f"(вес {num(e['weight'])}): " + "; ".join(e.get("reasons") or []))

    def counterparty(self, c: dict, direction: str) -> None:
        who = "получатель платежей компании" if direction == "recipients" else "отправитель платежей компании"
        share = "платежей" if direction == "recipients" else "поступлений"
        self.add(c["ref"], f"{c['id']} — {who}; отрасль: {c.get('okved_name') or 'неизвестна'}; "
                           f"{c.get('share', 0) * 100:.0f}% {share}. Платёж не говорит о типе отношений.")

    def chunk(self, c: dict) -> None:
        stale = " (МАТЕРИАЛ УСТАРЕЛ)" if c.get("stale") else ""
        self.add(c["ref"], f"«{c.get('doc_title', '')}», {c.get('published_on', '')}, с. {c.get('page', '')}{stale}: "
                           f"{c.get('content', '')}")
        if c.get("stale"):
            self.stale[c["ref"]] = f"«{c.get('doc_title', '')}» от {c.get('published_on', '')}"

    def forecast(self, f: dict) -> None:
        unit = "%" if f.get("unit") == "pct" else " ₽"
        note = f"; {f['note']}" if f.get("note") else ""
        # Дата документа — чтобы модель могла сравнить прогноз с более ранними версиями во фрагментах обзоров.
        date = f", {f['published_on']}" if f.get("published_on") else ""
        title = FORECAST_TITLES.get(f["indicator"], f["indicator"])
        self.add(f["ref"], f"Прогноз Альфа-Банка: {title}, {f.get('period', '')} — {num(f['value'])}{unit} "
                           f"(«{f.get('doc_title', '')}»{date}, с. {f.get('page', '')}{note})")

    def market(self, m: dict) -> None:
        pts = m.get("points") or []
        if not pts:
            return
        first, last = pts[0], pts[-1]
        unit = "%" if m["indicator"] == "key_rate" else " ₽"
        change = (last["value"] / first["value"] - 1) * 100 if first["value"] else 0
        self.add(m["ref"], f"{MARKET_TITLES.get(m['indicator'], m['indicator'])} на {last['date']} — "
                           f"{num(last['value'])}{unit}; на {first['date']} — {num(first['value'])}{unit} "
                           f"(изменение {change:+.1f}%). Данные ЦБ.")

    def prompt_block(self) -> str:
        return "\n".join(f"[{ref}] {text}" for ref, text in self.text.items())


MECHANISM_BLOCKS = ("risks", "opportunities")
EVENT_PREFIXES = ("news:", "chunk:", "forecast:", "market:", "counterparty:")


def check_claim(c, sources: Sources, block: str) -> dict | None:
    """Утверждение после проверки или None, если backend его отбросит."""
    return check_claim_why(c, sources, block)[0]


def check_claim_why(c, sources: Sources, block: str) -> tuple[dict | None, str]:
    """Утверждение после проверки и причина, если оно отброшено."""
    if not isinstance(c, dict) or not isinstance(c.get("text"), str) or not c["text"].strip():
        return None, "нет текста"
    kind = c.get("kind")
    if block == "bank_view":
        kind = "alfa_analytics"  # позиция банка — только из его материалов
    elif kind not in KINDS:
        kind = "model"  # неизвестный тип (например, "action") — вывод модели, ссылки проверяются ниже
    refs, unknown = [], []
    for r in c.get("sources") or []:
        if not isinstance(r, str):
            continue
        r = r.strip().strip("[]")
        if r in sources.text:
            if r not in refs:
                refs.append(r)
        else:
            unknown.append(r)
    if not refs:
        return None, "нет существующих ссылок" + (f" ({', '.join(unknown[:3])})" if unknown else "")
    if kind in KIND_PREFIXES and not any(r.startswith(KIND_PREFIXES[kind]) for r in refs):
        if kind == "fact" and block != "bank_view":
            kind = "model"  # факт со ссылкой только на профиль — по сути вывод о компании
        else:
            return None, f"{kind} без ссылки " + "/".join(KIND_PREFIXES[kind])
    if kind == "fact" and not any(r.startswith(KIND_PREFIXES["fact"]) and r not in sources.unverified
                                  for r in refs):
        kind = "model"  # непроверенный ввод пользователя не становится фактом из-за наличия news:ref
    if block in MECHANISM_BLOCKS:
        # Риск и возможность — механизм «факт события → признак компании» (ML-3): без обеих ссылок это общий
        # тезис, а не вывод для этой компании.
        if not any(r.startswith("feature:") for r in refs):
            return None, "нет ссылки на признак компании (feature:)"
        if not any(r.startswith(EVENT_PREFIXES) for r in refs):
            return None, "нет ссылки на событие, материал банка или данные"
    out = {"text": c["text"].strip(), "kind": kind, "sources": refs}
    if block == "actions" and c.get("product") in PRODUCTS:
        out["product"] = c["product"]
    return out, ""


def numbers(text: str) -> set[str]:
    """Числа текста в одном написании: «14,00» и «14» — одно число, «09» и «9» — тоже (даты 2026-09-11)."""
    out = set()
    for n in NUMBER.findall(text or ""):
        n = n.replace(",", ".")
        if "." in n:
            n = n.rstrip("0").rstrip(".")
        out.add(n.lstrip("0") or "0")
    return out


def unsupported_numbers(text: str, refs: list[str], sources: Sources, extra: str = "") -> list[str]:
    """Числа утверждения, которых нет ни в одном его источнике, ни в словах пользователя (extra: вопрос и прежние
    реплики — допущение «курс 100» берётся оттуда). Однозначные числа не проверяются: «1–2 квартала», «3 шага»."""
    allowed = numbers(" ".join(sources.text.get(r, "") for r in refs) + " " + extra)
    return sorted(n for n in numbers(text) if len(n.replace(".", "")) > 1 and n not in allowed)


def check_insight(raw: dict, sources: Sources) -> tuple[dict, list[str]]:
    """Приводит черновик к контракту Insight. Возвращает разбор и описания отброшенных утверждений.
    Число утверждения (больше одной цифры) должно быть в одном из его источников."""
    ins, dropped = {}, []
    for block in BLOCKS:
        items = raw.get(block) if isinstance(raw.get(block), list) else []
        kept = []
        for c in items:
            claim, why = check_claim_why(c, sources, block)
            if claim and (bad := unsupported_numbers(claim["text"], claim["sources"], sources)):
                # Числа и даты — только из источников утверждения, как в чате: без этого выдуманную цифру
                # ловит лишь LLM-проверка, а её пропускают, когда LLM недоступна.
                claim, why = None, "в источниках нет: " + ", ".join(bad)
            if claim:
                kept.append(claim)
            else:
                text = c.get("text", "") if isinstance(c, dict) else str(c)
                dropped.append(f"{block}: {str(text)[:80]} — {why}")
        ins[block] = kept
    ins["headline"] = str(raw.get("headline") or "").strip()
    ins["limitations"] = [s.strip() for s in raw.get("limitations") or [] if isinstance(s, str) and s.strip()]
    return ins, dropped


def all_claims(ins: dict) -> list[tuple[str, int, dict]]:
    return [(b, i, c) for b in BLOCKS for i, c in enumerate(ins.get(b) or [])]
