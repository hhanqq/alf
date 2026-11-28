"""Клиент LLM-шлюза организаторов (OpenAI-совместимый, LiteLLM) и учёт расхода.

Шлюз сам считает стоимость запроса в рублях: usage.cost в ответе. Рассуждения отключаем —
иначе короткий ответ дорожает в десятки раз, а при малом max_tokens ответа нет вовсе.
"""

import asyncio
import json
import logging
import os
import re
import tempfile
import time
from dataclasses import dataclass, field
from datetime import date, datetime, timedelta, timezone
from pathlib import Path

import httpx

log = logging.getLogger(__name__)


class LLMError(Exception):
    usage: "Usage | None" = None  # расход неудачного вызова: деньги за попытки уже списаны


class LLMUnavailable(LLMError):
    """Шлюз или модель недоступны: сеть, таймаут, 429, 5xx. Ответ по существу не получен."""


class BudgetExceeded(LLMError):
    pass


class BudgetStorageError(RuntimeError):
    """Учёт расхода недоступен: дальнейшие платные обращения запрещены."""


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
    storage_path: Path | str | None = None
    _storage_error: str = field(default="", init=False, repr=False)

    def __post_init__(self) -> None:
        if self.storage_path is None:
            return
        self.storage_path = Path(self.storage_path)
        try:
            try:
                data = json.loads(self.storage_path.read_text(encoding="utf-8"))
            except FileNotFoundError:
                pass
            else:
                self._load(data)
            self._roll()
            self._persist()  # confirm writable storage before the first paid call
        except (OSError, ValueError, TypeError, KeyError) as e:
            self._fail_storage(e)

    def _fail_storage(self, error: Exception) -> None:
        self.spent_rub = max(self.spent_rub, self.limit_rub)
        self._storage_error = f"Budget storage unavailable ({self.storage_path}): {error}"
        raise BudgetStorageError(self._storage_error) from error

    def _load(self, data: dict) -> None:
        def amount(value):
            return type(value) in (int, float) and 0 <= value < float("inf")

        if not isinstance(data, dict):
            raise ValueError("snapshot must be an object")
        day = data["day"]
        if not isinstance(day, str) or date.fromisoformat(day).isoformat() != day:
            raise ValueError("invalid snapshot day")
        if day > datetime.now(timezone.utc).date().isoformat():
            raise ValueError("snapshot day is in the future")
        if not amount(data["spent_rub"]):
            raise ValueError("invalid spent_rub")
        for key in ("calls", "tokens_in", "tokens_out"):
            if type(data[key]) is not int or data[key] < 0:
                raise ValueError(f"invalid {key}")
        by_model = data["by_model"]
        if (not isinstance(by_model, dict)
                or any(not isinstance(k, str) or not amount(v) for k, v in by_model.items())):
            raise ValueError("invalid by_model")
        self.day, self.spent_rub = day, data["spent_rub"]
        self.calls, self.tokens_in, self.tokens_out = data["calls"], data["tokens_in"], data["tokens_out"]
        self.by_model = dict(by_model)

    def _persist(self) -> None:
        if self.storage_path is None:
            return
        temporary = None
        try:
            self.storage_path.parent.mkdir(parents=True, exist_ok=True)
            with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=self.storage_path.parent,
                                             prefix=f".{self.storage_path.name}.", delete=False) as handle:
                temporary = handle.name
                # Keep full precision on disk; the public snapshot retains its existing rounding.
                json.dump({"day": self.day, "limit_rub": self.limit_rub, "spent_rub": self.spent_rub,
                           "calls": self.calls, "tokens_in": self.tokens_in, "tokens_out": self.tokens_out,
                           "by_model": self.by_model}, handle, allow_nan=False)
                handle.flush()
                os.fsync(handle.fileno())
            os.replace(temporary, self.storage_path)
        except (OSError, ValueError, TypeError) as e:
            self._fail_storage(e)
        finally:
            if temporary is not None:
                try:
                    os.unlink(temporary)
                except OSError:
                    pass

    def _roll(self) -> None:
        if self._storage_error:
            raise BudgetStorageError(self._storage_error)
        today = datetime.now(timezone.utc).date().isoformat()
        if today != self.day:
            self.day, self.spent_rub, self.calls, self.tokens_in, self.tokens_out = today, 0.0, 0, 0, 0
            self.by_model = {}
            self._persist()

    def exhausted(self) -> bool:
        self._roll()
        return self.spent_rub >= self.limit_rub

    def exhaust(self) -> None:
        self._roll()
        self.spent_rub = max(self.spent_rub, self.limit_rub)
        self._persist()

    def add(self, u: Usage) -> None:
        self._roll()
        self.spent_rub += u.cost_rub
        self.calls += 1
        self.tokens_in += u.tokens_in
        self.tokens_out += u.tokens_out
        self.by_model[u.model] = self.by_model.get(u.model, 0.0) + u.cost_rub
        self._persist()

    def snapshot(self) -> dict:
        self._roll()
        return {"day": self.day, "limit_rub": self.limit_rub, "spent_rub": round(self.spent_rub, 4),
                "calls": self.calls, "tokens_in": self.tokens_in, "tokens_out": self.tokens_out,
                "by_model": {k: round(v, 4) for k, v in self.by_model.items()}}


def _next_utc_midnight() -> float:
    """Метка времени ближайшей полуночи UTC — сброс дневного лимита ключа шлюза."""
    return (datetime.now(timezone.utc).replace(hour=0, minute=0, second=0, microsecond=0)
            + timedelta(days=1)).timestamp()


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
        # Дневной лимит ключа шлюза общий для всех потребителей (прод, dev, прогоны).
        # Когда он исчерпан, chat_json падает BudgetExceeded без запроса к шлюзу до полуночи UTC —
        # локальный Budget при этом не трогаем: его учёт расхода остаётся честным.
        self.key_blocked_until = 0.0

    @property
    def configured(self) -> bool:
        return bool(self.api_key)

    async def chat_json(self, model: str, system: str, user: str, max_tokens: int = 800,
                        retries: int = 2, schema: dict | None = None,
                        temperature: float = 0.0) -> tuple[dict, Usage]:
        """Один вызов с ответом-JSON. Не больше retries повторов на 429/5xx/таймаут и битый JSON.

        schema — JSON Schema ответа (structured output). Провайдер может соблюдать её не полностью,
        поэтому ответ всё равно проверяется кодом."""
        if time.time() < self.key_blocked_until:
            raise BudgetExceeded("дневной лимит ключа LLM-шлюза исчерпан до полуночи UTC")
        body = {
            "model": model,
            "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}],
            "temperature": temperature,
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
                    self.key_blocked_until = max(self.key_blocked_until, _next_utc_midnight())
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
            choice = data["choices"][0]
            content = choice["message"].get("content") or ""
            if choice.get("finish_reason") == "length":
                # Ответ оборван лимитом max_tokens: повтор с тем же лимитом оборвётся так же — не платим за него.
                log.warning("%s: answer cut by max_tokens=%d (%d tokens out)", model, max_tokens,
                            u.get("completion_tokens") or 0)
                last = LLMError(f"{model}: ответ оборван лимитом max_tokens={max_tokens}")
                break
            try:
                return parse_json(content), spent
            except LLMError as e:
                last = e
        err = last or LLMError(model)
        err.usage = spent
        raise err
