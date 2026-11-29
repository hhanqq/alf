"""Настройки из переменных окружения. Значения по умолчанию — для docker-compose."""

import os
from dataclasses import dataclass, field


def _env(name: str, default: str) -> str:
    return os.environ.get(name) or default


def _float(name: str, default: float) -> float:
    try:
        return float(os.environ[name])
    except (KeyError, ValueError):
        return default


def _int(name: str, default: int) -> int:
    try:
        return int(os.environ[name])
    except (KeyError, ValueError):
        return default


@dataclass
class Settings:
    embeddings_url: str = field(default_factory=lambda: _env("EMBEDDINGS_URL", "http://localhost:8081"))
    # Qdrant: кэш эмбеддингов, индекс аналитики (гибридный поиск), индекс сюжетов. Пусто — всё в памяти.
    qdrant_url: str = field(default_factory=lambda: os.environ.get("QDRANT_URL", ""))
    qdrant_api_key: str = field(default_factory=lambda: os.environ.get("QDRANT_API_KEY", ""))
    # Гибридный поиск по аналитике: константа RRF (классика из статьи Cormack и др. — 60; у Qdrant по умолчанию 2).
    # Большое k ценит согласие BM25 и векторного поиска, малое — первое место в одном из списков.
    rrf_k: int = field(default_factory=lambda: _int("RRF_K", 60))

    llm_base_url: str = field(default_factory=lambda: _env("LLM_BASE_URL", "https://changellenge.up.railway.app/v1"))
    llm_api_key: str = field(default_factory=lambda: os.environ.get("LLM_API_KEY", ""))
    classify_model: str = field(default_factory=lambda: _env("CLASSIFY_MODEL", "deepseek/deepseek-v4.1-flash"))
    classify_fallback_model: str = field(default_factory=lambda: _env("CLASSIFY_FALLBACK_MODEL", "z-ai/glm-5.3-flash"))
    classify_body_chars: int = field(default_factory=lambda: _int("CLASSIFY_BODY_CHARS", 0))  # 0 — новость целиком
    classify_geo: bool = field(default_factory=lambda: _env("CLASSIFY_GEO", "0") == "1")  # rank-v7.3: +geography
    llm_concurrency: int = field(default_factory=lambda: _int("LLM_CONCURRENCY", 8))
    llm_timeout_s: float = field(default_factory=lambda: _float("LLM_TIMEOUT_S", 60))
    # Дневной лимит на разметку внутри общих 500 ₽; сброс — 00:00 UTC, как у ключа.
    rank_daily_budget_rub: float = field(default_factory=lambda: _float("RANK_DAILY_BUDGET_RUB", 100))
    # Пусто — прежний учёт в памяти; задано — атомарные rank.json и insight.json.
    ml_budget_dir: str = field(default_factory=lambda: os.environ.get("ML_BUDGET_DIR", ""))

    # Агент разбора и чат. Список моделей через запятую: первая основная, дальше запасные.
    plan_models: str = field(default_factory=lambda: _env("PLAN_MODELS", "deepseek/deepseek-v4.1-flash,z-ai/glm-5.3-flash"))
    draft_models: str = field(default_factory=lambda: _env("DRAFT_MODELS", "deepseek/deepseek-v4.1-flash,z-ai/glm-5.3-flash"))
    verify_models: str = field(default_factory=lambda: _env("VERIFY_MODELS", "deepseek/deepseek-v4.1-flash,z-ai/glm-5.3-flash"))
    chat_models: str = field(default_factory=lambda: _env("CHAT_MODELS", "deepseek/deepseek-v4.1-flash,z-ai/glm-5.3-flash"))
    # Дневной лимит на разборы и чат; вместе с разметкой — не больше 500 ₽ ключа.
    insight_daily_budget_rub: float = field(default_factory=lambda: _float("INSIGHT_DAILY_BUDGET_RUB", 350))
    # LLM-проверка утверждений ответа чата по источникам (VERIFY_MODELS): +1 вызов и несколько секунд на вопрос.
    # Без неё утверждения ответа проверяются только кодом: ссылка существует и подходит к типу утверждения.
    chat_verify: bool = field(default_factory=lambda: _env("CHAT_VERIFY", "0") == "1")
    # A1-контракт воздержания: черновик может вернуть пустой actions с abstain_reason, проверяющий различает
    # неизвестную и опровергнутую предпосылку шага и может вернуть abstain, дозаполнение пустого actions
    # пропускается при явном решении о воздержании.
    action_check: bool = field(default_factory=lambda: _env("ACTION_CHECK", "0") == "1")
    # Эксперимент Б: при провале проверки (сняты утверждения или все шаги) — один повтор черновика
    # с фидбеком вместо смирения с урезанным ответом.
    self_repair: bool = field(default_factory=lambda: _env("SELF_REPAIR", "0") == "1")
    # Эксперимент 5: два черновика (temperature 0 и 0.7), оба через verify; выбор —
    # детерминированный арбитр (пустые блоки, снятые утверждения, число утверждений).
    draft_best_of_2: bool = field(default_factory=lambda: _env("DRAFT_BEST_OF_2", "0") == "1")
    # Link-check ленты (эксперимент В): LLM-вердикт связи события с компанией для топ-10
    # кандидатов каждой пары (компания, роль) в /v1/rank; надбавка к priority, кэш в памяти.
    link_check: bool = field(default_factory=lambda: _env("LINK_CHECK", "0") == "1")
    link_check_model: str = field(default_factory=lambda: _env("LINK_CHECK_MODEL", "deepseek/deepseek-v4.1-flash"))
    # Эксперимент E (claims-first): перед черновиком разбора LLM извлекает атомарные
    # факты с цитатами; в промпт черновика добавляется белый список фактов —
    # числа и утверждения только оттуда (цель: numbers_in_sources / no_dropped).
    claims_first: bool = field(default_factory=lambda: _env("CLAIMS_FIRST", "0") == "1")
    # Судья релевантности роли для топ-15 ленты (judge15_lab: +0.079 nDCG@5,
    # ансамбль 3 моделей +0.085): grade 0/1/2 → bonus 0/0.2/0.4 к priority.
    # Lab-проверка без link-check — связку проверять на holdout перед продом.
    judge_check: bool = field(default_factory=lambda: _env("JUDGE_CHECK", "0") == "1")
    judge_model: str = field(default_factory=lambda: _env("JUDGE_MODEL", "deepseek/deepseek-v4.1-flash"))
    # Learned-ранкер (catboost, models/learned_ranker.cbm): admission и порядок ленты
    # по p(релевантно) вместо формулы. Артефакт обязателен; без него флаг = no-op.
    # Принят 28.11: holdout v3 +0.07 nDCG@5, ноябрьский holdout прода +0.155 (0.575 vs 0.420).
    # В проде: LEARNED_SCORE=1 в /opt/alf/.env (как ACTION_CHECK/LINK_CHECK); откат — убрать переменную.
    learned_score: bool = field(default_factory=lambda: _env("LEARNED_SCORE", "0") == "1")
    # Переопределение порога admission learned-ранкера (0 = min_p из meta.json).
    # Holdout 29.11: p-дистрибуция на свежих данных смещена вниз, 0.3 голодает
    # ленты (nDCG 0.45 vs 0.75 при 0.1); калибровать по p-гистограмме прода.
    learned_min_p: float = field(default_factory=lambda: _float("LEARNED_MIN_P", 0.0))
    # LINK_GATE=1: link-check вердикт none удаляет матч из ленты (не только
    # sort-бонус). Оценка 29.11 на temporal-тесте new2: pair-P 0.46->0.74
    # при неизменном recall (oracle); с шумом проверки ~14% ожидаемо P~0.65.
    # Проверяются только топ-TOP_K кандидатов группы — непроверенные матчи
    # не трогаем (нет вердикта != none). В проде: LINK_GATE=1 в .env.
    link_gate: bool = field(default_factory=lambda: _env("LINK_GATE", "0") == "1")
    # H-A1: для /v1/assess события, чья оценка отброшена проверкой цитат, получают
    # один повторный вызов с текстом причины отказа (retry вместо unknown).
    assess_retry: bool = field(default_factory=lambda: _env("ASSESS_RETRY", "0") == "1")
    # H-I2: риски/возможности разбора — отдельным вызовом по уже проверенному
    # механизму, когда черновик оставил блок пустым.
    mech_call: bool = field(default_factory=lambda: _env("MECH_CALL", "0") == "1")

    # Склейка публикаций в сюжет (косинус bge-m3): кандидаты от STORY_SIM_LOW, дубль решает LLM (DEDUP_MODELS);
    # без LLM — дубль от STORY_SIM.
    story_sim: float = field(default_factory=lambda: _float("STORY_SIM", 0.82))
    story_sim_low: float = field(default_factory=lambda: _float("STORY_SIM_LOW", 0.70))
    dedup_models: str = field(default_factory=lambda: _env("DEDUP_MODELS", "deepseek/deepseek-v4.1-flash,z-ai/glm-5.3-flash"))
    story_window_h: float = field(default_factory=lambda: _float("STORY_WINDOW_H", 72))
    # Нормировка semantic: косинус bge-m3 новости и профиля ниже low — 0, выше high — 1.
    semantic_low: float = field(default_factory=lambda: _float("SEMANTIC_LOW", 0.45))
    semantic_high: float = field(default_factory=lambda: _float("SEMANTIC_HIGH", 0.60))
