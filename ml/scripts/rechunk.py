"""Перенарезка текста аналитики: фрагменты по подразделам и предложениям, до 512 токенов bge-m3, перекрытие 1–2 предложения.

Вход — data/analytics/chunks.json прежней нарезки (текст уже распознан). Текстовые фрагменты документа склеиваются
обратно в сплошной текст: фрагмент со строчной буквы после оборванного без точки — продолжение предложения.
Затем текст делится на подразделы по заголовкам, подраздел — на фрагменты равного размера по границам предложений;
заголовок подраздела повторяется в каждом его фрагменте. Графики не меняются; таблица длиннее 512 токенов делится
по строкам с повтором названия и шапки.
Токены считает токенизатор TEI (тот же bge-m3, что строит векторы).

python -m scripts.rechunk <chunks.json> <out.json>     (в контейнере ML: нужен EMBEDDINGS_URL)
"""
import json
import math
import os
import re
import sys

import httpx

MAX_TOKENS = 512
OVERLAP_TOKENS = 80  # перекрытие: последние предложения предыдущего фрагмента, не больше стольких токенов
MIN_CHARS = 80

_END = re.compile(r"[.!?…»\"):;]\s*$")
_STOP = re.compile(r"[.!?…]\s*$")
_SENT = re.compile(r"(?<=[.!?…])\s+(?=[«\"(\-–•А-ЯЁA-Z0-9])")
_BULLET = re.compile(r"^\s*[-–•]")
# Точка сокращения не конец предложения: «(см. Рис. 7)», «в 2026 г. рост», инициалы «Э. Набиуллина».
_ABBR = re.compile(r"(?:\b(?:[Рр]ис|см|гг?|т\.\s?ч|т\.\s?е|т|руб|млрд|млн|трлн|тыс|п\.\s?п|б\.\s?п|др|пр|ст|[Тт]абл|"
                   r"ед|кв|мес|долл|ок|прим|стр|[А-ЯЁA-Z])\.)$")


def split_sentences(p: str) -> list[str]:
    out: list[str] = []
    for s in _SENT.split(p):
        if out and _ABBR.search(out[-1]):
            out[-1] += " " + s
        elif s.strip():
            out.append(s)
    return out


class Tokens:
    def __init__(self, url: str):
        self.url, self.cache = url.rstrip("/"), {}

    def count(self, texts: list[str]) -> list[int]:
        todo = list({t for t in texts if t not in self.cache})
        for i in range(0, len(todo), 32):
            batch = todo[i:i + 32]
            r = httpx.post(self.url + "/tokenize", json={"inputs": batch, "add_special_tokens": False}, timeout=60)
            r.raise_for_status()
            for t, toks in zip(batch, r.json()):
                self.cache[t] = len(toks)
        return [self.cache[t] for t in texts]


def is_heading(p: str) -> bool:
    return len(p) <= 120 and not _END.search(p) and not _BULLET.match(p)


def paragraphs(items: list[dict]) -> list[tuple[str, int]]:
    """Сплошной текст документа абзацами (текст, страница начала). Разрезы прежней нарезки сшиваются."""
    out: list[tuple[str, int]] = []
    for it in items:
        for j, p in enumerate(x.strip() for x in it["content"].split("\n")):
            if not p:
                continue
            if j == 0 and out and not _STOP.search(out[-1][0]) and p[0].islower():
                out[-1] = (out[-1][0] + " " + p, out[-1][1])  # продолжение оборванного предложения
            else:
                out.append((p, it["page"]))
    return out


def sections(paras: list[tuple[str, int]]) -> list[tuple[str, list[tuple[str, int, int]]]]:
    """Подразделы: заголовок (подряд идущие строки-заголовки) и предложения тела (текст, номер абзаца, страница)."""
    out, head, body = [], [], []
    for k, (p, page) in enumerate(paras):
        if is_heading(p):
            if body:
                out.append(("\n".join(head), body))
                head, body = [], []
            head.append(p)
        else:
            body += [(s, k, page) for s in split_sentences(p)]
    if body:
        out.append(("\n".join(head), body))
    return out


def render(head: str, sents: list[tuple[str, int, int]]) -> str:
    lines, para = [], None
    for s, k, _ in sents:
        if k == para:
            lines[-1] += " " + s
        else:
            lines.append(s)
            para = k
    return "\n".join(([head] if head else []) + lines)


def pack(head: str, body: list[tuple[str, int, int]], tok: Tokens) -> list[tuple[str, int]]:
    """Фрагменты подраздела: (текст, страница). Размер — поровну, но не больше MAX_TOKENS с заголовком."""
    head_t = tok.count([head])[0] + 1 if head else 0
    lens = tok.count([s for s, _, _ in body])
    budget = MAX_TOKENS - head_t
    total = sum(lens) + len(lens)
    target = total / max(1, math.ceil(total / (budget - OVERLAP_TOKENS))) if total > budget else budget
    out, start = [], 0
    while start < len(body):
        end, size = start, 0
        while end < len(body) and (end == start or size + lens[end] + 1 <= min(budget, target + 40)):
            size += lens[end] + 1
            end += 1
        # Перекрытие: последние предложения предыдущего фрагмента, пока укладываются в OVERLAP_TOKENS.
        lead, used = start, 0
        if out:
            while lead > 0 and used + lens[lead - 1] <= OVERLAP_TOKENS and size + used + lens[lead - 1] <= budget \
                    and start - lead < 2:
                lead -= 1
                used += lens[lead]
        out.append((render(head, body[lead:end]), body[start][2]))
        start = end
    return out


def split_table(content: str, tok: Tokens) -> list[str]:
    """Таблица длиннее MAX_TOKENS — на равные части по строкам; название и шапка повторяются в каждой части,
    примечание под таблицей — в последней."""
    if tok.count([content])[0] <= MAX_TOKENS:
        return [content]
    lines = content.split("\n")
    first = next((i for i, l in enumerate(lines) if l.startswith("|")), None)
    if first is None or first + 2 >= len(lines):
        return [content]
    last = max(i for i, l in enumerate(lines) if l.startswith("|"))
    head, rows, note = lines[:first + 2], lines[first + 2:last + 1], lines[last + 1:]
    parts = math.ceil(tok.count([content])[0] / (MAX_TOKENS - 40))
    while parts < len(rows):
        size = math.ceil(len(rows) / parts)
        out = ["\n".join(head + rows[i:i + size] + (note if i + size >= len(rows) else []))
               for i in range(0, len(rows), size)]
        if max(tok.count(out)) <= MAX_TOKENS:
            return out
        parts += 1
    return ["\n".join(head + [r]) for r in rows]


def main() -> None:
    src, dst = sys.argv[1], sys.argv[2]
    tok = Tokens(os.environ.get("EMBEDDINGS_URL", "http://embeddings"))
    items = json.load(open(src, encoding="utf-8"))
    docs: dict[str, list[dict]] = {}
    for it in items:
        docs.setdefault(it["doc_id"], []).append(it)
    result = []
    for doc_id, its in docs.items():
        frags = []  # (страница, порядок, фрагмент)
        for n, it in enumerate(its):
            if it["kind"] == "table":
                frags += [(it["page"], n + j / 100, {**it, "content": part})
                          for j, part in enumerate(split_table(it["content"], tok))]
            elif it["kind"] != "text":
                frags.append((it["page"], n, {**it}))
        text_items = [it for it in its if it["kind"] == "text"]
        first = {id(it): n for n, it in enumerate(its)}
        order = first[id(text_items[0])] if text_items else 0
        for m, (head, body) in enumerate(sections(paragraphs(text_items))):
            for content, page in pack(head, body, tok):
                if len(content) >= MIN_CHARS:
                    frags.append((page, order + m / 1000, {"doc_id": doc_id, "page": page, "kind": "text",
                                                           "content": content}))
        frags.sort(key=lambda f: (f[0], f[2]["kind"] != "text", f[1]))
        result += [f[2] for f in frags]
    counts = tok.count([r["content"] for r in result])
    text = [c for r, c in zip(result, counts) if r["kind"] == "text"]
    print(f"fragments {len(result)} (text {len(text)}), text tokens min {min(text)} median "
          f"{sorted(text)[len(text) // 2]} max {max(text)}; all max {max(counts)}")
    json.dump(result, open(dst, "w", encoding="utf-8"), ensure_ascii=False, indent=1)


if __name__ == "__main__":
    main()
