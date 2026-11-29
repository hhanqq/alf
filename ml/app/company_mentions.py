"""Буквальный поиск названий, указанных в ответ на уточнение, в доступной ролевой ленте."""
import re


def company_names(extracted: str, question: str) -> list[str]:
    if not isinstance(extracted, str):
        return []
    names = list(dict.fromkeys(name.strip() for name in extracted.splitlines() if name.strip()))
    if not names or any(len(name) > 200 or name not in question or not any(ch.isalnum() for ch in name)
                        for name in names):
        return []
    return names


def _words(text: str) -> str:
    return ' '.join(re.findall(r'\w+', text.casefold().replace('ё', 'е')))


def matching_publications(names: list[str], publications: list[dict]) -> tuple[list[tuple[dict, list[str]]], list[str]]:
    terms = {}
    for name in names:
        words = _words(name)
        # В заголовках часто опускают организационно-правовую форму из пользовательского запроса.
        terms[name] = re.sub(r'^(ооо|пао|ао|оао|зао) ', '', words)
    found = set()
    articles = []
    for item in publications:
        if not (isinstance(item.get("id"), int) and item["id"] > 0 and item.get("ref") == f"news:{item['id']}"
                and isinstance(item.get("title"), str) and item["title"].strip()):
            continue
        fields = [_words(str(item.get(key) or '')) for key in ('title', 'summary', 'body')]
        matches = [name for name, term in terms.items()
                   if any(f' {term} ' in f' {field} ' for field in fields)]
        if matches:
            articles.append((item, matches))
            found.update(matches)
    return articles, [name for name in names if name not in found]
