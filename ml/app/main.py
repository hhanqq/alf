"""ML-сервис: /v1/rank, /v1/assess, /v1/insight (SSE), /v1/chat, /v1/research, /v1/versions, /health."""

import asyncio
import json
import logging
from contextlib import asynccontextmanager
from datetime import timedelta
from pathlib import Path

import httpx
from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse, PlainTextResponse, Response, StreamingResponse

from .agent import CHAT_PROMPT_VERSION, TEMPLATE_VERSION
from .agent import Agent, AgentError, AgentModels, ContextExceeded, InvalidAgentRequest, request_role
from .assessment import PROMPT_VERSION as IMPACT_VERSION, QuickAssessment
from .card_preview import CardPreview
from .analytics import AnalyticsIndex, QdrantAnalytics
from .classifier import PROMPT_VERSION as RANK_VERSION, Classifier
from .collection import CollectionAgent
from .config import Settings
from .dedup import DedupConfig, Deduper
from .embed import Embedder
from .llm import LLM, Budget, LLMUnavailable
from .judgecheck import JudgeChecker
from .linkcheck import LinkChecker
from .qdrant import Qdrant, QdrantError
from .ranker import Ranker
from .research import NewsResearch
from .scoring import SemanticRange
from .stories import NEWS_COLLECTION, QdrantStories, StoryIndex
from .vectors import PROFILES_COLLECTION, ProfileVectors, QdrantProfiles
from .tools import ToolError

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s: %(message)s")
log = logging.getLogger("ml")


def _models(s: str) -> list[str]:
    return [m.strip() for m in s.split(",") if m.strip()]


def build(s: Settings) -> dict:
    """Собирает сервис. С QDRANT_URL кэш эмбеддингов, индекс аналитики и индекс сюжетов живут в Qdrant,
    без него — в памяти процесса (тесты, локальная разработка)."""
    llm = LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, s.llm_concurrency)
    window = timedelta(hours=s.story_window_h)
    qdrant = Qdrant(s.qdrant_url, s.qdrant_api_key) if s.qdrant_url else None
    embedder = Embedder(s.embeddings_url)
    if qdrant:
        stories, profiles = QdrantStories(qdrant, window), QdrantProfiles(qdrant)
        index = QdrantAnalytics(embedder, qdrant, rrf_k=s.rrf_k)
    else:
        stories, profiles, index = StoryIndex(window), ProfileVectors(), AnalyticsIndex(embedder)
    budget_dir = Path(s.ml_budget_dir) if s.ml_budget_dir else None
    rank_budget = Budget(s.rank_daily_budget_rub, storage_path=budget_dir / "rank.json" if budget_dir else None)
    insight_budget = Budget(s.insight_daily_budget_rub, storage_path=budget_dir / "insight.json" if budget_dir else None)
    classifier = Classifier(llm, rank_budget, s.classify_model, s.classify_fallback_model, s.classify_body_chars,
                            geo=s.classify_geo)
    # Проверка дублей LLM — часть разметки ленты и тратит тот же дневной лимит.
    dedup = Deduper(stories, llm, rank_budget, _models(s.dedup_models),
                    DedupConfig(low=s.story_sim_low, fallback=s.story_sim))
    linkcheck = LinkChecker(llm, s.link_check_model, rank_budget) if s.link_check else None
    judgecheck = JudgeChecker(llm, s.judge_model, rank_budget) if s.judge_check else None
    learned = None
    if s.learned_score:
        try:
            from .learned import LearnedRanker
            if LearnedRanker.available():
                learned = LearnedRanker()
                if s.learned_min_p > 0:
                    learned.min_p = s.learned_min_p
                log.info("learned-ranker loaded: %s (%d features, min_p=%.2f)",
                         learned.version, len(learned.roles), learned.min_p)
            else:
                log.warning("LEARNED_SCORE=1 but models/learned_ranker.cbm missing — formula stays")
        except Exception as e:
            log.warning("learned-ranker load failed, formula stays: %s", e)
    ranker = Ranker(embedder, classifier, dedup, SemanticRange(s.semantic_low, s.semantic_high), profiles,
                    linkcheck=linkcheck, judgecheck=judgecheck, learned=learned,
                    link_gate=s.link_gate and linkcheck is not None)
    agent = Agent(llm, insight_budget, index,
                  AgentModels(_models(s.plan_models), _models(s.draft_models), _models(s.verify_models),
                              _models(s.chat_models)), chat_verify=s.chat_verify,
                  action_check=s.action_check, self_repair=s.self_repair,
                  draft_best_of_2=s.draft_best_of_2, claims_first=s.claims_first,
                  mech_call=s.mech_call)
    return {"ranker": ranker, "agent": agent, "research": NewsResearch(embedder, stories, agent),
            "rank_budget": rank_budget, "insight_budget": insight_budget,
            "qdrant": qdrant}


async def setup_qdrant(c: dict) -> None:
    """Коллекции и индексы payload; Qdrant может подниматься дольше ML — несколько попыток."""
    q: Qdrant = c["qdrant"]
    for attempt in range(30):
        try:
            await q.ensure_collection(PROFILES_COLLECTION)
            await q.ensure_collection(NEWS_COLLECTION, float_fields=("published",))
            await c["agent"].index.setup()
            log.info("qdrant ready: %s", q.url)
            return
        except (httpx.HTTPError, QdrantError) as e:
            log.warning("qdrant setup attempt %d: %s", attempt + 1, e)
            await asyncio.sleep(2)
    raise RuntimeError("Qdrant недоступен")


@asynccontextmanager
async def lifespan(app: FastAPI):
    settings = Settings()
    app.state.c = build(settings)
    if app.state.c["qdrant"]:
        await setup_qdrant(app.state.c)
    if not settings.llm_api_key:
        log.warning("LLM_API_KEY не задан: новая разметка и разборы недоступны; правила не подменяют ML")
    yield


app = FastAPI(title="alf-ml", lifespan=lifespan)


@app.get("/health")
async def health() -> PlainTextResponse:
    return PlainTextResponse("ok")


@app.get("/v1/versions")
async def versions(request: Request) -> dict:
    """Версии промптов, которыми ML отвечает сейчас. Backend не отдаёт из кэша разбор, сделанный другой версией:
    после выката нового промпта старые разборы пересобираются при открытии."""
    return {"insight": [request.app.state.c["agent"].insight_version, TEMPLATE_VERSION], "chat": CHAT_PROMPT_VERSION, "impact": IMPACT_VERSION,
            "rank": RANK_VERSION}


@app.get("/stats")
async def stats(request: Request) -> dict:
    """Расход за день и состояние индексов — для отладки, backend не вызывает."""
    c = request.app.state.c
    return {"rank_budget": c["rank_budget"].snapshot(), "insight_budget": c["insight_budget"].snapshot(),
            "analytics_chunks": len(c["agent"].index.chunks), "analytics_ready": c["agent"].index.ready,
            "qdrant": bool(c["qdrant"]), **(await c["ranker"].stats())}


async def _until_disconnect(request: Request, work):
    """Cancel queued LLM calls when the Go worker closes its request."""
    async def wait_for_disconnect():
        while (await request.receive())["type"] != "http.disconnect":
            pass

    job = asyncio.create_task(work)
    disconnected = asyncio.create_task(wait_for_disconnect())
    try:
        await asyncio.wait({job, disconnected}, return_when=asyncio.FIRST_COMPLETED)
        return job.result() if job.done() else None
    finally:
        job.cancel()
        disconnected.cancel()
        await asyncio.gather(job, disconnected, return_exceptions=True)


@app.post("/v1/rank")
async def rank(request: Request) -> Response:
    c = request.app.state.c
    req = await request.json()
    try:
        resp = await _until_disconnect(request, c["ranker"].rank(req))
    except (httpx.HTTPError, QdrantError, LLMUnavailable) as e:
        # Эмбеддинги, Qdrant или LLM недоступны: ошибка вернёт пачку в очередь без списания попытки.
        log.error("rank: %s", e)
        return JSONResponse({"error": str(e)}, status_code=503)
    except ValueError as e:
        return JSONResponse({"error": str(e)}, status_code=400)
    if resp is None:
        return Response(status_code=499)
    ranked = sum(r["status"] == "ranked" for r in resp["results"])
    log.info("rank: news=%d ranked=%d spent=%.3f", len(resp["results"]), ranked, c["rank_budget"].snapshot()["spent_rub"])
    return JSONResponse(resp)


def _sse(event: str, data) -> bytes:
    return f"event: {event}\ndata: {json.dumps(data, ensure_ascii=False)}\n\n".encode()


@app.post("/v1/insight")
async def insight(request: Request) -> StreamingResponse:
    agent: Agent = request.app.state.c["agent"]
    req = await request.json()
    try:
        request_role(req)
    except ValueError as e:
        return JSONResponse({"error": str(e)}, status_code=400)
    queue: asyncio.Queue = asyncio.Queue()

    async def emit(step: dict) -> None:
        await queue.put(_sse("step", step))

    async def on_section(section: dict) -> None:
        await queue.put(_sse("section", section))

    async def work() -> None:
        try:
            ins = await agent.insight(req, emit, on_section=on_section)
            await queue.put(_sse("insight", ins))
        except ContextExceeded as e:
            log.warning("insight run=%s: %s", req.get("run_id"), e)
            await queue.put(_sse("error", {"code": "context_exceeded", "message": str(e)}))
        except AgentError as e:
            log.error("insight run=%s: %s", req.get("run_id"), e)
            detail = {"message": str(e)}
            if isinstance(e, ContextExceeded):
                detail["code"] = "context_exceeded"
            await queue.put(_sse("error", detail))
        except Exception as e:  # поток обязан закончиться insight или error
            log.exception("insight run=%s", req.get("run_id"))
            await queue.put(_sse("error", {"message": f"внутренняя ошибка ML: {type(e).__name__}"}))
        finally:
            await queue.put(None)

    async def stream():
        task = asyncio.create_task(work())
        try:
            while (item := await queue.get()) is not None:
                yield item
        finally:
            if not task.done():
                task.cancel()

    return StreamingResponse(stream(), media_type="text/event-stream", headers={"Cache-Control": "no-cache"})


@app.post("/v1/chat")
async def chat(request: Request) -> Response:
    agent: Agent = request.app.state.c["agent"]
    req = await request.json()
    try:
        return JSONResponse(await agent.chat(req))
    except InvalidAgentRequest as e:
        return JSONResponse({"error": str(e)}, status_code=400)
    except ContextExceeded as e:
        log.warning("chat run=%s: %s", req.get("run_id"), e)
        return JSONResponse({"code": "context_exceeded", "error": str(e)}, status_code=413)
    except AgentError as e:
        log.error("chat run=%s: %s", req.get("run_id"), e)
        return JSONResponse({"error": str(e)}, status_code=502)


@app.post("/v1/assess")
async def assess(request: Request) -> Response:
    try:
        req = await request.json()
        result = await _until_disconnect(request, QuickAssessment(request.app.state.c["agent"]).assess(req))
        return Response(status_code=499) if result is None else JSONResponse(result)
    except ValueError as e:
        return JSONResponse({"error": str(e)}, status_code=400)
    except AgentError as e:
        log.error("assess: %s", e)
        return JSONResponse({"error": str(e)}, status_code=502)


@app.post("/v1/collection")
async def collection(request: Request) -> Response:
    try:
        req = await request.json()
        return JSONResponse(await CollectionAgent(request.app.state.c["agent"]).respond(req))
    except ValueError as e:
        return JSONResponse({"error": str(e)}, status_code=400)
    except AgentError as e:
        log.error("collection: %s", e)
        return JSONResponse({"error": str(e)}, status_code=502)


@app.post("/v1/preview")
async def preview(request: Request) -> Response:
    try:
        req = await request.json()
        return JSONResponse(await CardPreview(request.app.state.c["agent"]).preview(req))
    except (ValueError, UnicodeDecodeError) as e:
        return JSONResponse({"error": str(e)}, status_code=400)
    except AgentError as e:
        log.error("preview: %s", e)
        return JSONResponse({"error": str(e)}, status_code=502)


@app.post("/v1/research")
async def research(request: Request) -> Response:
    try:
        return JSONResponse(await request.app.state.c["research"].search(await request.json()))
    except (ValueError, KeyError, TypeError):
        return JSONResponse({"error": "неверный запрос поиска"}, status_code=400)
    except (httpx.HTTPError, QdrantError, ToolError) as e:
        log.error("research: %s", e)
        return JSONResponse({"error": "поиск публикаций временно недоступен"}, status_code=503)
