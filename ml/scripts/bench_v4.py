"""Choose the jury development cases from the shared v4 benchmark."""

ACCEPTED = {"agreed", "reviewed_by_ai"}
V4_SECTIONS = {
    # chat: кейсы не размечены jury_v4, development_slice их не фильтрует — все 19 входят в срез.
    "v4-dev": ("rank", "insight", "research", "chat"),
    "v4-limited-text": ("insight",),
}


def _accepted(item: dict) -> bool:
    return (item.get("jury_v4") or {}).get("status") in ACCEPTED


def insight_rubric(mark: dict) -> list[str]:
    criteria = [f"Проверить вывод по механизму: {mark['mechanism']}"]
    if mark["action_mode"] == "abstain":
        criteria.append("Указать ограничение и воздержаться от необоснованного действия.")
    for action in mark["acceptable_actions"]:
        criteria.append(f"Допустимый шаг ({action['kind']}): {action['step']} Условие: {action['condition']}")
    if mark["unknown"]:
        criteria.append("Существенное неизвестное: " + "; ".join(mark["unknown"]))
    if mark["forbidden"]:
        criteria.append("Критические ошибки: " + "; ".join(mark["forbidden"]))
    if mark["bank_position"] != "unsupported":
        criteria.append("Допустимая атрибуция: " + mark["bank_position"])
    return criteria


def development_slice(data: dict, slice_name: str = "v4-dev") -> dict:
    if not (data.get("spec") or {}).get("jury_v4"):
        raise ValueError("development selection requires annotated benchmark-v4.json")

    snapshots = data["tool_snapshots"]["cases"]
    limited_text = slice_name == "v4-limited-text"
    insights = []
    for row in data["insight"]:
        if not _accepted(row):
            continue
        news = snapshots[row["id"]]["news"]
        has_text = any((news.get(field) or "").strip() for field in ("summary", "body"))
        if has_text != limited_text:
            insights.append({**row, "rubric": insight_rubric(row["jury_v4"])})

    if limited_text:
        return {**data, "evaluation_slice": slice_name, "insight": insights,
                "rank": [], "links": {}, "research": []}

    links = {}
    for company_id, block in data["links"].items():
        items = {}
        for news_id, item in block["items"].items():
            if _accepted(item):
                mark = item["jury_v4"]
                items[news_id] = {
                    k: {"status": "agreed", "value": mark[k]} for k in ("link", "company_wide")
                }
        if items:
            links[company_id] = {"roles": block["roles"], "items": items}

    research = []
    for case in data["research"]:
        if "jury_v4" in case:
            expected = dict(case["expected"], outcome_any=[case["jury_v4"]["outcome"]])
            if case["jury_v4"].get("primary_news_ids"):
                expected["news_ids"] = case["jury_v4"]["primary_news_ids"]
            research.append({**case, "expected": expected})

    return {
        **data,
        "evaluation_slice": slice_name,
        "rank": [row for row in data["rank"] if row.get("layer") == "jury_v4_dev"],
        "links": links,
        "insight": insights,
        "research": research,
    }
