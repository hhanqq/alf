"""Клиент LLM-шлюза организаторов (OpenAI-совместимый, LiteLLM) и учёт расхода.

Шлюз сам считает стоимость запроса в рублях: usage.cost в ответе. Рассуждения отключаем —
иначе короткий ответ дорожает в десятки раз, а при малом max_tokens ответа нет вовсе.
"""

import asyncio
import json
import logging
import re
from dataclasses import dataclass, field
from datetime import datetime, timezone

import httpx

log = logging.getLogger(__name__)


class LLMError(Exception):
    usage: "Usage | None" = None  # расход неудачного вызова: деньги за попытки уже списаны


class LLMUnavailable(LLMError):
    """Шлюз или модель недоступны: сеть, таймаут, 429, 5xx. Ответ по существу не получен."""


class BudgetExceeded(LLMError):
    pass


@dataclass
class Usage:
    model: str
    tokens_in: int
    tokens_out: int
    cost_rub: float


@dataclass
class Budget:
    """Дневной лимит одной статьи расхода. День — по UTC, как сброс ключа."""
    limit_rub: float
    day: str = ""
    spent_rub: float = 0.0
    calls: int = 0
    tokens_in: int = 0
    tokens_out: int = 0
    by_model: dict = field(default_factory=dict)

    def _roll(self) -> None:
        today = datetime.now(timezone.utc).date().isoformat()
        if today != self.day:
            self.day, self.spent_rub, self.calls, self.tokens_in, self.tokens_out = today, 0.0, 0, 0, 0
            self.by_model = {}

    def exhausted(self) -> bool:
        self._roll()
        return self.spent_rub >= self.limit_rub

    def exhaust(self) -> None:
        self._roll()
        self.spent_rub = max(self.spent_rub, self.limit_rub)

    def add(self, u: Usage) -> None:
        self._roll()
        self.spent_rub += u.cost_rub
        self.calls += 1
        self.tokens_in += u.tokens_in
        self.tokens_out += u.tokens_out
        self.by_model[u.model] = self.by_model.get(u.model, 0.0) + u.cost_rub

    def snapshot(self) -> dict:
        self._roll()
        return {"day": self.day, "limit_rub": self.limit_rub, "spent_rub": round(self.spent_rub, 4),
                "calls": self.calls, "tokens_in": self.tokens_in, "tokens_out": self.tokens_out,
                "by_model": {k: round(v, 4) for k, v in self.by_model.items()}}


_FENCE = re.compile(r"^```(?:json)?\s*|\s*```$", re.MULTILINE)


def parse_json(text: str) -> dict:
    """JSON из ответа модели: снимает ```-ограждение и берёт первый объект."""
    text = _FENCE.sub("", text.strip())
    start, end = text.find("{"), text.rfind("}")
    if start < 0 or end <= start:
        raise LLMError("в ответе нет JSON-объекта")
    try:
        return json.loads(text[start:end + 1])
    except json.JSONDecodeError as e:
        raise LLMError(f"невалидный JSON: {e}") from e


class LLM:
    def __init__(self, base_url: str, api_key: str, timeout_s: float = 60, concurrency: int = 8,
                 client: httpx.AsyncClient | None = None):
        self.base_url = base_url.rstrip("/")
        self.api_key = api_key
        self.http = client or httpx.AsyncClient(timeout=timeout_s)
        self.sem = asyncio.Semaphore(concurrency)

    @property
    def configured(self) -> bool:
        return bool(self.api_key)

    async def chat_json(self, model: str, system: str, user: str, max_tokens: int = 800,
                        retries: int = 2, schema: dict | None = None) -> tuple[dict, Usage]:
        """Один вызов с ответом-JSON. Не больше retries повторов на 429/5xx/таймаут и битый JSON.

        schema — JSON Schema ответа (structured output). Провайдер может соблюдать её не полностью,
        поэтому ответ всё равно проверяется кодом."""
        body = {
            "model": model,
            "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}],
            "temperature": 0,
            "max_tokens": max_tokens,
            "response_format": ({"type": "json_schema", "json_schema": {"name": "answer", "strict": True, "schema": schema}}
                                if schema else {"type": "json_object"}),
            "reasoning": {"enabled": False},
        }
        spent = Usage(model, 0, 0, 0.0)  # расход по всем попыткам, включая неудачные
        last: LLMError | None = None
        for attempt in range(retries + 1):
            if attempt:
                await asyncio.sleep(min(8, 2 ** attempt))
            try:
                async with self.sem:
                    r = await self.http.post(self.base_url + "/chat/completions", json=body,
                                             headers={"Authorization": "Bearer " + self.api_key})
            except httpx.HTTPError as e:
                last = LLMUnavailable(f"{model}: {type(e).__name__}")
                continue
            if r.status_code != 200:
                text = r.text[:300]
                # LiteLLM: «Budget has been exceeded…», «ExceededTokenBudget…». Одного слова budget мало: исчерпание
                # блокирует разборы до конца дня, а слово бывает и в других ошибках.
                if "budget" in text.lower() and "exceed" in text.lower():
                    last = BudgetExceeded(f"{model}: {text}")
                    break
                if r.status_code in (429, 500, 502, 503, 504):
                    last = LLMUnavailable(f"{model}: HTTP {r.status_code}: {text}")
                    continue
                last = LLMError(f"{model}: HTTP {r.status_code}: {text}")
                break
            data = r.json()
            u = data.get("usage") or {}
            spent.tokens_in += u.get("prompt_tokens") or 0
            spent.tokens_out += u.get("completion_tokens") or 0
            spent.cost_rub += float(u.get("cost") or 0)
            content = data["choices"][0]["message"].get("content") or ""
            try:
                return parse_json(content), spent
            except LLMError as e:
                last = e
        err = last or LLMError(model)
        err.usage = spent
        raise err
