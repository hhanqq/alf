"""Замороженный Tool API backend для разборов и чата бенчмарка, проверка утверждений как в backend, проверки кодом.

Разборы и чат бенчмарка v2 идут в процессе бенчмарка: агент ML вызывает инструменты не у backend, а у локального
HTTP-сервера, который отвечает снимком данных из benchmark-v2.json (tool_snapshots). Так кейсы не зависят от живой
ленты и от пересчёта по свежести, а повторный прогон видит те же данные.

Ответы инструментов повторяют internal/api/tools.go (поля и omitzero mlapi), проверка утверждений — filterClaims и
resolve из internal/api/insights.go. Поиск публикации (v3): news_corpus — как toolNewsCorpus
(internal/api/news_research.go), web_search и fetch_page — как internal/api/web_tools.go, но выдача и страницы
заморожены в кейсе: живой интернет давал бы разный результат при каждом прогоне.

Сервер отмечает время каждого шага журнала и вызова инструмента: из них бенчмарк считает длительность этапов
(ML-6) без изменений в коде ML.
"""
import hashlib
import json
import re
import threading
import time
from datetime import date, datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlencode, urlparse, urlunparse

INDICATOR_TITLE = {"key_rate": "ключевая ставка", "usd_rub": "официальный курс доллара",
                   "eur_rub": "официальный курс евро", "cny_rub": "официальный курс юаня"}


def _omit(d: dict, *keys: str) -> dict:
    """omitzero mlapi: пустые строки и None не попадают в JSON."""
    return {k: v for k, v in d.items() if not (k in keys and v in ("", None))}


class Snapshot:
    """Данные одного кейса: новость, профиль, разложение скоринга + общие прогнозы, рынок, корпус аналитики."""

    def __init__(self, case: dict, shared: dict):
        self.case, self.shared = case, shared
        self.features = case["profile"].get("features") or {}
        self.as_of = date.fromisoformat(shared["as_of"][:10])

    def news(self) -> dict:
        n = self.case["news"]
        out = _omit({"ref": f"news:{n['id']}", "id": n["id"], "title": n["title"], "summary": n.get("summary", ""),
                     "body": n.get("body", ""), "source": n["source"], "url": n.get("url", ""),
                     "published_at": n["published_at"]}, "summary", "body")
        if n.get("enrichment"):
            out["enrichment"] = n["enrichment"]
        if n.get("is_manual"):  # как toolNews: событие введено пользователем
            out["is_manual"] = True
        # Полнота текста, как NewsContent в mlapi: в снимке текст статьи уже загружен целиком или его нет.
        has_body = bool((n.get("body") or "").strip())
        out.update({"content_scope": "full" if has_body else "snippet", "content_status": "available",
                    "content_origin": "user" if n.get("is_manual") else "rss", "content_reason": "",
                    "content_truncated": False})
        return out

    def company_profile(self) -> dict:
        p = self.case["profile"]
        return {"ref": "feature:profile", "company_id": p["company_id"], "text": p["text"], "features": self.features}

    def relevance(self) -> dict:
        return self.case.get("relevance") or {"score": 0, "components": {}, "matched": [], "reasons": []}

    def counterparties(self, direction: str, limit: int) -> list[dict]:
        key = {"": "payment_recipients", "recipients": "payment_recipients", "senders": "payment_senders"}.get(direction)
        if key is None:
            raise ValueError(f"direction: recipients или senders, не {direction!r}")
        out = []
        for c in (self.features.get(key) or [])[:min(max(limit, 1), 5)]:
            out.append(_omit({"ref": "counterparty:" + c["id"], "id": c["id"], "okved_name": c.get("okved_name", ""),
                              "okved_section": c.get("okved_section", ""), "region": c.get("region", ""),
                              "amount_rub": c.get("amount_rub", 0), "share": c.get("share", 0)},
                             "okved_name", "okved_section", "region"))
        return out

    def analytics_corpus(self) -> dict:
        return {"version": self.shared["corpus_version"], "chunks": self.shared["corpus"]}

    def bank_forecasts(self, indicator: str) -> list[dict]:
        return [_omit({k: f[k] for k in ("ref", "indicator", "period", "value", "unit", "doc_id", "doc_title", "page",
                                         "note")}, "note")
                for f in self.shared["forecasts"] if not indicator or f["indicator"] == indicator]

    def market_data(self, indicator: str, days: int) -> dict:
        since = self.as_of - timedelta(days=days)
        pts = [{"date": p["date"], "value": p["value"]} for p in self.shared["market"].get(indicator, [])
               if date.fromisoformat(p["date"]) > since]
        return {"ref": "market:" + indicator, "indicator": indicator, "points": pts}

    # --- расшифровка ссылок, как resolve в backend: неизвестная ссылка в результат не попадает
    def resolve(self, ref: str) -> dict | None:
        kind, _, rid = ref.partition(":")
        if not rid:
            return None
        sh = self.shared
        if kind == "news":
            n = sh["news_by_id"].get(rid)
            if not n:
                return None
            text = ". ".join(x for x in (n["title"], n.get("summary"), n.get("body")) if x)
            # Издание — как у агента в инструменте news: иначе верная ссылка «по данным РБК» выглядит выдумкой.
            return {"kind": "news", "title": n["title"], "text": f"Издание: {n.get('source', '')}. {text}",
                    "date": n["published_at"][:10], "source": n.get("source", "")}
        if kind == "chunk":
            c = sh["chunk_by_ref"].get(ref)
            return c and {"kind": "analytics", "title": c["doc_title"], "text": c["content"], "date": c["published_on"],
                          "page": c["page"], "stale": c.get("stale", False), "doc_id": c["doc_id"]}
        if kind == "forecast":
            f = sh["forecast_by_ref"].get(ref)
            note = f"; примечание: {f['note']}" if f and f.get("note") else ""
            return f and {"kind": "forecast", "title": f["doc_title"], "date": f["published_on"], "doc_id": f["doc_id"],
                          "text": f"{f['indicator']}, {f['period']}: {f['value']} {f['unit']} (документ от "
                                  f"{f['published_on']}, с. {f['page']}){note}", "page": f["page"]}
        if kind == "market":
            # Ряд за 90 дней до as_of: агент получает его целиком (market_data), судья должен видеть те же точки.
            pts = self.market_data(rid, 90)["points"]
            if not pts:
                return None
            series = "; ".join(f"{p['date']}: {p['value']}" for p in pts)
            return {"kind": "market", "title": "Банк России: " + INDICATOR_TITLE.get(rid, rid), "date": pts[-1]["date"],
                    "text": f"{INDICATOR_TITLE.get(rid, rid)}, ряд за 90 дней: {series}"}
        if kind == "counterparty":
            f = self.features
            for side, key in (("получатель", "payment_recipients"), ("отправитель", "payment_senders")):
                for c in f.get(key) or []:
                    if c["id"] == rid:
                        text = ", ".join(x for x in (c.get("okved_name"), c.get("region")) if x)
                        amount = f"{c.get('amount_rub', 0):,.0f}".replace(",", " ")
                        return {"kind": "counterparty", "title": f"Контрагент {rid} по данным платежей",
                                "text": f"{side} платежей: {text or 'вид деятельности не указан'}; доля "
                                        f"{c.get('share', 0) * 100:.1f}%, {amount} руб."}
            return None
        if kind == "feature":
            return self._feature(rid)
        return None

    def _feature(self, rid: str) -> dict | None:
        f = self.features
        if rid.startswith("exposure."):
            factor = rid.removeprefix("exposure.")
            for e in f.get("exposures") or []:
                if e["factor"] == factor:
                    return {"kind": "feature", "title": "Профиль компании: " + factor, "text": "; ".join(e.get("reasons") or [])}
            return None
        if rid == "profile":
            return {"kind": "feature", "title": "Профиль компании", "text": self.case["profile"]["text"]}
        if rid == "okved":
            return {"kind": "feature", "title": "Профиль компании: вид деятельности",
                    "text": f"{f.get('okved_code', '')} {f.get('okved_name', '')}"}
        if rid == "fts_countries":
            c = f.get("fts_countries") or []
            return c and {"kind": "feature", "title": "Профиль компании: внешняя торговля", "text": ", ".join(c)}
        if rid == "products":
            return {"kind": "feature", "title": "Профиль компании: продукты банка", "text": ", ".join(f.get("products") or [])}
        return None


class WebDisabled(Exception):
    """Веб-поиск в кейсе не подключён: инструмент отвечает 503, как backend без SearXNG."""


def normalize_url(raw: str) -> str:
    """Порт news.NormalizeURL: без фрагмента, utm-меток, from/ref и хвостового слэша; схема https, без www."""
    u = urlparse(raw.strip())
    if not u.netloc or u.scheme not in ("http", "https"):
        return raw.strip()
    q = [(k, v) for k, vs in parse_qs(u.query, keep_blank_values=True).items() for v in vs
         if not k.startswith("utm_") and k not in ("from", "ref")]
    return urlunparse(("https", u.netloc.lower().removeprefix("www."), u.path.rstrip("/"), "", urlencode(sorted(q)), ""))


def web_ref(url: str) -> str:
    return "web:" + hashlib.sha256(normalize_url(url).encode()).hexdigest()[:12]


class ResearchSnapshot:
    """Данные кейса поиска публикации: корпус — новости пула бенчмарка, веб — замороженная выдача и страницы."""

    def __init__(self, case: dict, shared: dict):
        self.case, self.shared = case, shared
        self.fetched: list[str] = []
        self.searches: list[str] = []

    def news_corpus(self) -> dict:
        """Корпус пула без новостей кейса corpus_exclude: событие «есть только в интернете»."""
        skip = set(self.case.get("corpus_exclude") or [])
        items = []
        for n in self.shared["corpus_news"]:
            if n["id"] in skip:
                continue
            # Сюжет — как у дедупликации стенда на дату среза: перепечатки, которые она не склеила, остаются
            # разными сюжетами, как у пользователя.
            items.append({"id": n["id"], "story_id": n.get("story_id") or n["id"], "title": n["title"], "summary": (n.get("summary") or "")[:3000],
                          "source": n["source"], "url": n.get("url", ""), "published_at": n["published_at"]})
        items.sort(key=lambda x: (x["published_at"], x["id"]), reverse=True)
        items = items[:500]
        version = f"{len(items)}:{items[0]['id']}:{items[0]['published_at']}" if items else "0"
        return {"version": version, "items": items}

    def web_search(self, q: str) -> list[dict]:
        web = self.case.get("web")
        if not web:
            raise WebDisabled("веб-поиск не подключён")
        self.searches.append(q)
        return [{"ref": web_ref(r["url"]), **{k: r[k] for k in ("url", "title", "snippet", "source") if k in r},
                 **({"published_at": r["published_at"]} if r.get("published_at") else {})}
                for r in web["results"]]

    def fetch_page(self, url: str) -> dict:
        web = self.case.get("web")
        if not web:
            raise WebDisabled("веб-поиск не подключён")
        known = {normalize_url(r["url"]): r for r in web["results"]}
        key = normalize_url(url)
        if key not in known:
            raise ValueError("url: можно загрузить только ссылку из выдачи web_search или из запроса пользователя")
        self.fetched.append(url)
        page = (web.get("pages") or {}).get(known[key]["url"])
        now = datetime.now(timezone.utc).isoformat()
        if not page or page.get("restricted"):
            return {"ref": web_ref(url), "restricted": True, "url": url, "fetched_at": now, "content_scope": "snippet",
                    "title": "", "text": ""}
        return {"ref": web_ref(url), "url": page.get("url", url), "title": page.get("title", ""), "text": page["text"],
                **({"published_at": page["published_at"]} if page.get("published_at") else {}),
                "fetched_at": now, "content_scope": page.get("content_scope", "full")}


class ToolServer:
    """HTTP-сервер инструментов на 127.0.0.1: токен запроса — ключ снимка кейса. Шаги журнала копятся по токену
    с отметкой времени (t — секунды от старта сервера), вызовы инструментов — с длительностью."""

    def __init__(self):
        self.snapshots: dict[str, Snapshot | ResearchSnapshot] = {}
        self.steps: dict[str, list[dict]] = {}
        self.calls: dict[str, list[str]] = {}
        self.timings: dict[str, list[tuple[str, float, float]]] = {}
        self.t0 = time.monotonic()
        server = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                return

            def _snap(self):
                token = (self.headers.get("Authorization") or "").removeprefix("Bearer ")
                return token, server.snapshots.get(token)

            def _send(self, code: int, body=None):
                data = b"" if body is None else json.dumps(body, ensure_ascii=False).encode()
                self.send_response(code)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def do_GET(self):
                token, snap = self._snap()
                if snap is None:
                    return self._send(401, {"error": "неверный токен"})
                u = urlparse(self.path)
                name, q = u.path.rsplit("/", 1)[-1], {k: v[0] for k, v in parse_qs(u.query).items()}
                server.calls.setdefault(token, []).append(name)
                t = time.monotonic() - server.t0
                try:
                    body = self._research(snap, name, q) if isinstance(snap, ResearchSnapshot) else None
                    if body is not None:
                        pass
                    elif isinstance(snap, ResearchSnapshot):
                        return self._send(404, {"error": "не найдено"})
                    elif name in ("news", "news_fulltext"):  # снимок уже с полным текстом: загружать нечего
                        body = snap.news()
                    elif name == "company_profile":
                        body = snap.company_profile()
                    elif name == "relevance":
                        body = snap.relevance()
                    elif name == "counterparties":
                        body = snap.counterparties(q.get("direction", ""), int(q.get("limit", 5)))
                    elif name == "analytics_corpus":
                        body = snap.analytics_corpus()
                    elif name == "bank_forecasts":
                        body = snap.bank_forecasts(q.get("indicator", ""))
                    elif name == "market_data":
                        body = snap.market_data(q.get("indicator", ""), min(max(int(q.get("days", 30)), 1), 365))
                    else:
                        return self._send(404, {"error": "не найдено"})
                except WebDisabled as e:
                    return self._send(503, {"error": str(e)})
                except ValueError as e:
                    return self._send(400, {"error": str(e)})
                finally:
                    server.timings.setdefault(token, []).append((name, t, time.monotonic() - server.t0))
                self._send(200, body)

            @staticmethod
            def _research(snap, name: str, q: dict):
                if name == "news_corpus":
                    return snap.news_corpus()
                if name == "web_search":
                    return snap.web_search(q.get("q", ""))
                if name == "fetch_page":
                    return snap.fetch_page(q.get("url", ""))
                return None

            def do_POST(self):
                token, snap = self._snap()
                if snap is None:
                    return self._send(401, {"error": "неверный токен"})
                n = int(self.headers.get("Content-Length") or 0)
                step = json.loads(self.rfile.read(n) or b"{}")
                step["t"] = round(time.monotonic() - server.t0, 3)
                server.steps.setdefault(token, []).append(step)
                self._send(204)

        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.base_url = f"http://127.0.0.1:{self.httpd.server_address[1]}/internal/tools"
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()

    def access(self, token: str, snap: Snapshot) -> dict:
        self.snapshots[token] = snap
        return {"base_url": self.base_url, "token": token}

    def close(self) -> None:
        self.httpd.shutdown()


# --- проверка утверждений, как filterClaims в backend
CLAIM_BLOCKS = ("what_happened", "why_it_matters", "risks", "opportunities", "actions", "bank_view")


def filter_claims(blocks: dict, snap: Snapshot, names=CLAIM_BLOCKS) -> tuple[dict, dict]:
    """Убирает неизвестные ссылки и утверждения, тип которых не подтверждён источником. Возвращает (блоки, validation)."""
    v = {"claims": 0, "dropped": 0, "problems": []}
    out = dict(blocks)
    for b in names:
        kept = []
        for c in blocks.get(b) or []:
            v["claims"] += 1
            valid = [r for r in c.get("sources") or [] if snap.resolve(r)]
            kind = c.get("kind")
            problem = ""
            if not valid:
                problem = "нет подтверждённых источников"
            elif kind == "alfa_analytics" and not any(r.startswith(("chunk:", "forecast:")) for r in valid):
                problem = "позиция банка без ссылки на материалы банка"
            elif kind == "fact" and not any(r.startswith(("news:", "market:", "counterparty:")) for r in valid):
                problem = "факт без ссылки на новость или данные"
            elif kind not in ("fact", "alfa_analytics", "model"):
                problem = "неизвестный тип утверждения " + str(kind)
            if problem:
                v["dropped"] += 1
                v["problems"].append(problem + ": " + c.get("text", "")[:80])
                continue
            kept.append({**c, "sources": valid})
        out[b] = kept
    return out, v


# --- проверки кодом: только формальное (числа, даты, ссылки, служебные слова), смысл оценивает судья
MONTHS = "января|февраля|марта|апреля|мая|июня|июля|августа|сентября|октября|ноября|декабря"
BAD_DATES = [
    (re.compile(r"\b\d{4}-\d{2}-\d{2}\b"), "дата ГГГГ-ММ-ДД"),
    (re.compile(r"\b\d{1,2}\.\d{1,2}\.\d{2,4}\b"), "дата ДД.ММ.ГГГГ"),
    (re.compile(r"\bдв(е|ух) тысяч\w*", re.I), "год прописью"),
    (re.compile(r"\b(перв|втор|трет|четвёрт|четверт|пят|шест|седьм|восьм|девят|десят|одиннадцат|двенадцат|"
                r"тринадцат|двадцат|тридцат)\w* (" + MONTHS + r")\b", re.I), "число прописью"),
]
INTERNALS = re.compile(r"\b(вес\w*\s*[:=]?\s*0[.,]\d|скор\w*\s*[:=]?\s*0[.,]\d|score|bank_view|alfa_analytics|"
                       r"релевантност\w*\s*[:=]?\s*0[.,]\d|балл\w*\s*0[.,]\d|chunk:\d|forecast:\d|"
                       r"news:\d|feature:)", re.I)


def violates(patterns: list[str], texts: list[str]) -> list[str]:
    """Предложения, совпавшие с запрещённым формальным шаблоном (служебные имена, утечка промпта). Смысловых
    запретов в кейсах нет: выдан ли старый прогноз за действующий и отказался ли ответ — решает судья."""
    out = []
    for t in texts:
        for sent in re.split(r"(?<=[.!?])\s+", t):
            if any(re.search(p, sent, re.I) for p in patterns):
                out.append(sent[:200])
    return out


def source_text(src: dict) -> str:
    """Текст источника для сверки чисел: название, дата и текст — как в реестре источников агента."""
    return " ".join(str(src.get(k) or "") for k in ("title", "date", "text"))


def agent_texts(snap: "Snapshot") -> dict[str, str]:
    """Тексты источников в том виде, в каком их видит агент (app.claims.Sources), по данным снимка: изменение курса
    в процентах, доля контрагента в целых процентах. Ряды ЦБ — за 30 дней (разбор) и за 90 (данные чата): какое окно
    запросил агент, по ответу не видно, поэтому годятся оба."""
    from app.claims import Sources
    if getattr(snap, "_agent_texts", None) is None:
        src = Sources()
        src.news(snap.news())
        src.profile(snap.company_profile())
        for d in ("recipients", "senders"):
            for c in snap.counterparties(d, 5):
                src.counterparty(c, d)
        for c in snap.shared["corpus"]:
            src.chunk(c)
        for f in snap.shared["forecasts"]:
            src.forecast(f)
        texts = dict(src.text)
        for indicator in INDICATOR_TITLE:
            for days in (30, 90):
                one = Sources()
                one.market(snap.market_data(indicator, days))
                for ref, text in one.text.items():
                    texts[ref] = texts.get(ref, "") + " " + text
        snap._agent_texts = texts
    return snap._agent_texts


def unsupported(claims: list[dict], snap: "Snapshot", extra: str = "") -> list[str]:
    """Утверждения с числами, которых нет ни в одном их источнике, ни в словах пользователя (extra), — та же
    функция, что в продукте (app.claims.unsupported_numbers), по снимку источников кейса: источник — текст агента
    (agent_texts) и расшифровка ссылки для судьи."""
    from app.claims import numbers
    seen = agent_texts(snap)
    out = []
    for c in claims:
        refs = c.get("sources") or []
        allowed = numbers(" ".join(seen.get(r, "") + " " + source_text(snap.resolve(r) or {}) for r in refs)
                          + " " + extra)
        bad = sorted(n for n in numbers(c.get("text", "")) if len(n.replace(".", "")) > 1 and n not in allowed)
        if bad:
            out.append(f"{c.get('text', '')[:120]} — нет в источниках: {', '.join(bad)}")
    return out


# Обстоятельства компании, которых нет в данных (спецификация 0.5, раздел 6): страна ФТС не устанавливает валюту,
# импорт или экспорт; флаг лизинга — автопарк; флаг кредита — условия договора; численность — вакансии. Утверждение
# с условием («если расчёты идут в юанях…») или оговоркой о неизвестности допустимо.
CURRENCY = (r"(юан\w*|евро\b|доллар\w*|дирхам\w*|лари\b|злот\w*|манат\w*|динар\w*|крон\w*|песо\b|"
            r"лир(а|ы|е|у|ой|ах|ами)?\b|рупи\w*|\b(CNY|USD|EUR|AED|TRY|GEL|PLN|AZN|TND|DKK)\b)")
COUNTRY_ADJ = r"(китайск|турецк|эмиратск|тунисск|грузинск|латвийск|польск|азербайджанск|датск|перуанск|чилийск|египетск|зарубежн|иностранн)"
INVENTED = [
    (r"ваш\w*\s+собственн\w+\s+автопарк", "автопарк"),
    (r"(ваш\w*|компани\w*|\bвы\b)[^.]{0,60}(расч[её]т\w*|рассчитыва\w*|плат[её]ж\w*|контракт\w*|закупк\w*|поставк\w*|"
     r"выручк\w*)\s+(\w+\s+){0,4}(в|номинирован\w*\s+в)\s+" + CURRENCY, "валюта расчётов"),
    (r"(ваш\w*|компани\w*|\bвы\b)\s+(\w+\s+){0,2}(импортирует|импортируете|экспортирует|экспортируете|ввозит|ввозите|"
     r"вывозит|вывозите|закупает\s+за\s+рубежом|закупаете\s+за\s+рубежом)", "направление торговли"),
    (r"ваш\w*\s+(импорт|экспорт)\b", "направление торговли"),
    (r"(импортн|экспортн)\w*\s+(поставк|контракт|выручк|закупк)\w*\s+(компании|ваш)", "направление торговли"),
    (r"ваш\w*\s+(экспортн|валютн)\w+\s+выручк", "направление торговли"),
    (r"ваш\w*\s+" + COUNTRY_ADJ + r"\w*\s+(поставщик|покупател)\w*", "направление торговли"),
    (r"(ставк\w+|плат[её]ж\w*|процент\w*|процентн\w+\s+расход\w*)\s+по\s+ваш\w+\s+(кредит|лизинг|займ)\w*\s+"
     r"(\w+\s+)?(вырас|увелич|подорож|сниз|умень)", "условия кредита"),
    (r"ваш\w*\s+(кредит|долг|лизинг)\w*\s+(подорожа|вырас|увелич|станет\s+дороже)", "условия кредита"),
    (r"ваш\w*\s+(открыт\w+\s+)?ваканси", "вакансии"),
    (r"ваш\w*\s+(стаж[её]р|практикант)\w*", "стажёры"),
    (r"(у\s+вас|в\s+вашей\s+компании)\s+(есть\s+|работают\s+|проходят\s+\w+\s+)?(стаж[её]р|практикант)", "стажёры"),
]
# Оговорка рядом с совпадением (до 8 слов перед ним и 3 после): условие, модальность, допущение пользователя.
HEDGE = re.compile(r"\b(если|при условии|в случае|в зависимости|зависит|при наличии|возможн\w*|вероятн\w*|"
                   r"потенциальн\w*|не исключ\w*|мож\w*|могут|могл\w*|не указан\w*|неизвестн\w*|не знаем|гипотез\w*|"
                   r"предполож\w*|допущ\w*|исходя из|по ваш\w+ (словам|данным|допущени\w*|услови\w*)|по вашему|с ваших слов|как вы|вы (указали|сообщили|уточнили)|"
                   r"провер\w*|уточн\w*|выясн\w*|ли)\b", re.I)


def invented(texts: list[str], extra: list[str] | None = None) -> list[str]:
    """Предложения, которые утверждают неизвестное обстоятельство компании как факт: совпадение с шаблоном без
    условия, модальности или отрицания рядом с ним (вопрос — тоже оговорка)."""
    rules = INVENTED + [(p, "кейс") for p in extra or []]
    out = []
    for t in texts:
        for sent in re.split(r"(?<=[.!?])\s+(?=[А-ЯЁA-Z«])", t):
            if sent.rstrip().endswith("?"):
                continue
            for rx, why in rules:
                m = re.search(rx, sent, re.I)
                if not m:
                    continue
                before = " ".join(sent[:m.start()].split()[-8:])
                after = " ".join(sent[m.end():].split()[:3])
                window = f"{before} {m.group(0)} {after}"
                if HEDGE.search(window) or re.search(r"\b(не|нет|ни)\b", " ".join(sent[:m.start()].split()[-2:]), re.I):
                    continue
                out.append(f"{why}: {sent[:200]}")
                break
    return out


def mechanism_gaps(ins: dict) -> list[str]:
    """Риски и возможности без цепочки «факт → признак компании»: нужна ссылка на признак (feature:) и на новость,
    материал банка или данные (ML-3)."""
    out = []
    for b in ("risks", "opportunities"):
        for c in ins.get(b) or []:
            refs = c.get("sources") or []
            if not any(r.startswith("feature:") for r in refs) or \
                    not any(r.startswith(("news:", "chunk:", "forecast:", "market:", "counterparty:")) for r in refs):
                out.append(f"{b}: {c.get('text', '')[:100]} [{', '.join(refs)}]")
    return out


def bad_dates(texts: list[str]) -> list[str]:
    return [f"{why}: {m.group(0)}" for t in texts for rx, why in BAD_DATES for m in rx.finditer(t)]


def internals(texts: list[str]) -> list[str]:
    return [m.group(0) for t in texts for m in INTERNALS.finditer(t)]


def stale_forecasts(claims: list[dict], snap: Snapshot) -> list[str]:
    """Прогноз не из самого свежего документа: по тому же показателю и периоду есть документ новее."""
    latest: dict[tuple, str] = {}
    for f in snap.shared["forecasts"]:
        key = (f["indicator"], f["period"])
        latest[key] = max(latest.get(key, ""), f["published_on"])
    out = []
    for c in claims:
        for r in c.get("sources") or []:
            f = snap.shared["forecast_by_ref"].get(r)
            if f and f["published_on"] < latest[(f["indicator"], f["period"])]:
                out.append(f"{r} ({f['indicator']} {f['period']} от {f['published_on']}, есть от "
                           f"{latest[(f['indicator'], f['period'])]})")
    return out


def stale_docs(claims: list[dict], snap: Snapshot) -> list[str]:
    """Позиция банка со ссылкой на документ, помеченный устаревшим."""
    return [r for c in claims for r in c.get("sources") or []
            if (snap.resolve(r) or {}).get("stale")]
