import json
from datetime import datetime, timezone
from pathlib import Path

from app.priority import feed_priority, priority_reasons
from scripts.bench import product_feed

FIXTURE = Path(__file__).resolve().parents[2] / "contracts" / "feed_priority_v1.json"


def test_feed_priority_contract():
    for row in json.loads(FIXTURE.read_text(encoding="utf-8")):
        reasons = priority_reasons(row["role"], row)
        assert reasons == row["reasons"], row
        assert feed_priority(row["score"], reasons) == row["priority"], row


def test_product_feed_uses_score_to_choose_representative_and_priority_to_sort():
    scores = {1: 0.61, 2: 0.76, 3: 0.76, 4: 0.4}
    priorities = {1: 0.76, 2: 0.76, 3: 0.76, 4: 0.95}
    roots = {1: 1, 2: 2, 3: 3, 4: 1}
    published = dict.fromkeys(scores, datetime(2026, 1, 1, tzinfo=timezone.utc))
    assert product_feed(scores, priorities, roots, published) == [3, 2, 1]
