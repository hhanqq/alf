"""A1 (ML_JURY_FINAL_PLAN): реплей проверяющей модели на сохранённых черновиках.

Берёт bench/a0/*.json с состояниями verify_io (точный набор источников и вход
проверяющего) и прогоняет тот же черновик через альтернативную инструкцию
проверяющей модели — без повторного черновика и дозаполнения. Это первый шаг A1:
меняется только VERIFY_SYSTEM, оркестрация не трогается.

  python -m scripts.a1_verify_replay --a0 bench/a0/a0-base2.json \
      --prompt a1 --out bench/a0/a1-replay.json

Варианты --prompt: baseline (текущий VERIFY_SYSTEM), a1 (проверка предпосылки
действий + abstain), a1b (a1 без abstain-сигнала — для разделения эффекта).
"""
import argparse
import asyncio
import copy
import json
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from app.claims import Sources, all_claims  # noqa: E402
from app.config import Settings  # noqa: E402
from app.llm import LLM  # noqa: E402
from app.verification import VERIFY_SCHEMA, apply_review, review_prompt  # noqa: E402

# Реплейные варианты до ac2: issues + legacy-поле abstain (строка; "" — поля нет).
REPLAY_SCHEMA = {**VERIFY_SCHEMA,
                 "required": ["issues", "abstain"],
                 "properties": {**VERIFY_SCHEMA["properties"],
                                "abstain": {"type": "string"}}}

VERIFY_A1 = VERIFY_SYSTEM + """

Действия (блок actions): для каждого действия определи его предпосылку — что должно
быть правдой о компании или мире, чтобы шаг имел смысл (например, «маршруты проходят
через регион действия меры», «есть кредит с плавающей ставкой», «есть платежи в USD»).
- Предпосылка подтверждена источниками или профилем → оставь действие.
- Предпосылка неизвестна → rewrite: переформулируй как проверку условия
  («проверьте, есть ли…») — это допустимый полезный шаг.
- Предпосылка опровергнута данными (профиль или сценарий прямо показывает отсутствие
  основания, например, операций в регионе действия меры) → remove.
- Условие «если…» в тексте не заменяет отсутствия предпосылки: если основание
  заведомо отсутствует, действие убирай, а не маскируй условием.
Если после проверки не осталось ни одного действия с подтверждённой или
проверяемой предпосылкой — добавь в ответ поле "abstain": "краткая причина на
русском" и убери все actions через issues."""

VERIFY_A1B = VERIFY_A1.replace(
    'Если после проверки не осталось ни одного действия с подтверждённой или\n'
    'проверяемой предпосылкой — добавь в ответ поле "abstain": "краткая причина на\n'
    'русском" и убери все actions через issues.',
    "")

PROMPTS = {"baseline": VERIFY_SYSTEM, "a1": VERIFY_A1, "a1b": VERIFY_A1B}


def rebuild_sources(state: dict) -> Sources:
    src = Sources()
    s = state.get("sources") or {}
    if "text" in s:  # полная запись verify_io
        src.text.update(s["text"])
        src.unverified.update(s.get("unverified") or [])
        src.stale.update(s.get("stale") or {})
        src.limited.update(s.get("limited") or {})
        src.related.update(s.get("related") or [])
    else:  # ранняя запись: плоский ref→text
        src.text.update(s)
    return src


async def replay_case(llm, case_row: dict, prompt: str, model: str) -> dict:
    vio = next((s for s in case_row.get("states") or [] if s.get("stage") == "verify_io"), None)
    if not vio:
        return {"id": case_row["id"], "error": "нет verify_io в состояниях"}
    ins = copy.deepcopy(vio["ins"])
    sources = rebuild_sources(vio)
    claims = all_claims(ins)
    user = review_prompt(claims, sources)
    raw, usage = await llm.chat_json(model, PROMPTS[prompt], user, max_tokens=3000,
                                     schema=REPLAY_SCHEMA)
    review = apply_review(ins, claims, sources, raw)
    abstain = raw.get("abstain") if isinstance(raw, dict) else None
    return {
        "id": case_row["id"], "prompt": prompt, "model": usage.model,
        "cost_rub": round(usage.cost_rub, 4),
        "abstain": abstain,
        "actions_before": len(vio["ins"].get("actions") or []),
        "actions_after": len([c for c in ins.get("actions") or [] if c]),
        "rejected": [{"text": i.original.get("text"), "reason": i.reason} for i in review.rejected],
        "rewritten": [{"text": i.original.get("text"), "reason": i.reason,
                       "replacement": (i.replacement or {}).get("text")} for i in review.rewritten],
        "ins": ins,
        "raw": raw,
    }


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--a0", required=True)
    ap.add_argument("--prompt", choices=sorted(PROMPTS), default="a1")
    ap.add_argument("--model", default="")
    ap.add_argument("--out", default="")
    args = ap.parse_args()

    data = json.loads(Path(args.a0).read_text(encoding="utf-8"))
    s = Settings()
    model = args.model or (s.verify_models.split(",")[0].strip() if s.verify_models else "")
    llm = LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, 4)

    rows = []
    for case_row in data["runs"]:
        try:
            rows.append(await replay_case(llm, case_row, args.prompt, model))
        except Exception as e:  # noqa: BLE001 — реплей не должен ронять пакет
            rows.append({"id": case_row["id"], "error": str(e)[:300]})
        r = rows[-1]
        print(f"{r['id']}: actions {r.get('actions_before')}→{r.get('actions_after')} "
              f"abstain={bool(r.get('abstain'))} rej={len(r.get('rejected') or [])} "
              f"cost={r.get('cost_rub')}")

    out = {"a0": args.a0, "prompt": args.prompt, "model": model, "rows": rows,
           "spent_rub": round(sum(r.get("cost_rub") or 0 for r in rows), 4)}
    path = Path(args.out or args.a0.replace(".json", f".{args.prompt}-replay.json"))
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(out, ensure_ascii=False, indent=1), encoding="utf-8")
    print(f"→ {path} ({out['spent_rub']} ₽)")


if __name__ == "__main__":
    asyncio.run(main())
