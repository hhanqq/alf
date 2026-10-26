"""One authorized demo article; no changes to browser company/session or feed."""
import datetime
import http.cookiejar
import json
from pathlib import Path
import time
import urllib.error
import urllib.request

BASE = "http://localhost:8080"
ROOT = Path(__file__).resolve().parent
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


def api(path, body=None):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(BASE + path, data=data, headers={"Content-Type": "application/json"})
    with opener.open(request, timeout=45) as response:
        return json.load(response)


proof = {"started_at": datetime.datetime.now(datetime.timezone.utc).isoformat(), "passed": False,
         "story_id": 1192, "news_id": 72339, "live": True}
try:
    api("/api/session", {"login": "grain-ceo", "password": "alfa-demo-2026"})
    api("/api/session/role", {"role": "ceo"})
    me = api("/api/me")
    proof["context"] = {key: me.get(key) for key in ("company_id", "role")}
    items = api("/api/feed?story_id=1192&limit=1")
    assert len(items) == 1 and items[0]["news_id"] == 72339, "Original publication is not selected in this demo feed"
    proof["feed_summary_chars"] = len(items[0].get("summary", ""))
    before = api("/api/stories/1192/preview")
    proof["before"] = before
    value = api("/api/stories/1192/preview", {})
    proof["accepted"] = value
    for _ in range(90):
        if value["status"] != "pending":
            break
        time.sleep(2)
        value = api("/api/stories/1192/preview")
    proof["result"] = value
    assert value["status"] in ("ready", "insufficient"), "Unexpected result"
    if value["status"] == "insufficient":
        assert value.get("reason") in ("title_only", "insufficient_evidence")
    else:
        assert 0 < len(value["summary"]) <= 140
    again = api("/api/stories/1192/preview", {})
    assert again == value, "Repeated read/post did not reuse the result"
    proof["cached_repeat"] = True
    proof["passed"] = True
except Exception as error:
    # No cookies, tokens or arbitrary HTTP response bodies in this public proof.
    proof["error"] = f"{type(error).__name__}: {error}"
finally:
    proof["finished_at"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    (ROOT / "source-live-verification.json").write_text(json.dumps(proof, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps(proof, ensure_ascii=False))
