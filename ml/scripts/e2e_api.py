"""Сквозная проверка через API backend: вход, лента, разбор события (SSE), источники, уточняющий вопрос.

Только стандартная библиотека — запускается на сервере рядом со стеком:
python3 ml/scripts/e2e_api.py [http://127.0.0.1:8080] [login] [story_index]
"""
import http.cookiejar
import json
import sys
import time
import urllib.request

base = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8080"
login = sys.argv[2] if len(sys.argv) > 2 else "fuel-cfo"
pick = int(sys.argv[3]) if len(sys.argv) > 3 else 0
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


def call(method, path, body=None, timeout=60):
    req = urllib.request.Request(base + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Content-Type": "application/json"})
    return opener.open(req, timeout=timeout)


call("POST", "/api/session", {"login": login, "password": "alfa-demo-2026"})
feed = json.load(call("GET", "/api/feed?limit=10"))
print(f"feed {login}: {len(feed)} items")
for i, it in enumerate(feed[:10]):
    print(f"  {i}. {it.get('score', 0):.3f} {it.get('title', '')[:90]}")
if not feed:
    sys.exit("пустая лента")
story = feed[pick]
sid = story.get("story_id") or story.get("id")

t0 = time.time()
resp = call("POST", f"/api/stories/{sid}/insight?refresh=1", timeout=330)
event, insight_id = "", None
for raw in resp:
    line = raw.decode().rstrip("\n")
    if line.startswith("event:"):
        event = line[6:].strip()
    elif line.startswith("data:"):
        data = json.loads(line[5:])
        if event == "step":
            print(f"  [{time.time() - t0:5.1f}s] {data.get('kind'):6s} {data.get('title')} — {str(data.get('detail', ''))[:120]}")
        elif event == "done":
            insight_id = data.get("insight_id")
        elif event == "error":
            sys.exit(f"ERROR: {data}")
print(f"insight {insight_id} in {time.time() - t0:.1f}s")

view = json.load(call("GET", f"/api/insights/{insight_id}"))
ins = view["insight"]
print("validation:", view.get("validation"))
print("headline:", ins["headline"], "| confidence:", ins["confidence"], "| model:", ins["model"])
for block in ("what_happened", "why_it_matters", "risks", "opportunities", "actions", "bank_view"):
    print(f"-- {block}")
    for c in ins[block]:
        print(f"   [{c['kind']}] {c['text']}  {c['sources']}{' ' + c['product'] if c.get('product') else ''}")
print("-- limitations:", ins["limitations"])
print("trace kinds:", [s.get("kind") + (":" + s["tool"] if s.get("tool") else "") for s in view.get("trace", [])])

chat = json.load(call("POST", f"/api/insights/{insight_id}/chat",
                      {"question": "Какой прогноз ключевой ставки у банка и что это значит для нас?", "history": []},
                      timeout=200))
print("chat:", json.dumps(chat, ensure_ascii=False)[:1500])
