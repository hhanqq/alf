"""Клиент Tool API backend на время одного запуска агента.

Адрес и токен приходят в каждом запросе (поле tools) и не хранятся. Вызовы инструментов backend журналирует
сам; ML пишет через log_step только свои шаги: план, поиск, вызовы LLM, самопроверку.
"""

import logging

import httpx

log = logging.getLogger(__name__)


class ToolError(Exception):
    pass


class Tools:
    def __init__(self, access: dict, client: httpx.AsyncClient | None = None):
        self.base = access["base_url"].rstrip("/")
        self.headers = {"Authorization": "Bearer " + access["token"]}
        self.http = client or httpx.AsyncClient(timeout=30)
        self.calls: list[str] = []

    async def get(self, name: str, **params):
        """GET инструмента. 404 — нет объекта: возвращает None."""
        self.calls.append(name)
        try:
            r = await self.http.get(f"{self.base}/{name}", params={k: v for k, v in params.items() if v is not None},
                                    headers=self.headers)
        except httpx.HTTPError as e:
            raise ToolError(f"tool {name}: {type(e).__name__}") from e
        if r.status_code == 404:
            return None
        if r.status_code != 200:
            raise ToolError(f"tool {name}: status {r.status_code}: {r.text[:300]}")
        return r.json()

    async def log_step(self, kind: str, title: str, detail=None, model: str = "", tokens_in: int = 0,
                       tokens_out: int = 0, cost_rub: float = 0.0, duration_ms: int | None = None) -> None:
        """Шаг в журнал backend. Ошибка журнала не прерывает работу агента.

        duration_ms — длительность этапа (backend считает по ней p50 и p95), не больше часа."""
        body = {"kind": kind, "title": title}
        if duration_ms is not None:
            body["duration_ms"] = max(0, min(3_600_000, int(duration_ms)))
        if detail:
            body["detail"] = detail
        if model:
            body.update(model=model, tokens_in=tokens_in, tokens_out=tokens_out, cost_rub=round(cost_rub, 6))
        try:
            await self.http.post(f"{self.base}/log_step", json=body, headers=self.headers)
        except httpx.HTTPError as e:
            log.warning("log_step: %s", e)
