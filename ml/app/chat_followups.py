"""Проверка реплик, которые пользователь может выбрать после ответа помощника."""
import re


ENTER_COMPETITORS = "Хочу указать конкурентов для поиска событий"
INDUSTRY_FOLLOWUP = "Какие отраслевые события за последние 30 дней важны для нашей компании?"

# «Назовите компании из публикации» может быть обычной просьбой пользователя.
# Признак подмены автора — помощник обещает собрать ответ или запрашивает выбор собеседника.
_ASSISTANT_OFFER = re.compile(
    r"(?:^|[,;.!?]\s*|\bи\s+|\bчтобы\s+|\bтогда\s+)я\s+(?:затем\s+|тогда\s+|смогу\s+)?"
    r"(?:соберу|собрать|проверю|подготовлю|подберу|посмотрю|проанализирую|покажу|сравню|найду)\b"
    r"|^(?:хотите(?:\s+ли)?|нужно\s+ли\s+вам)\b",
    re.IGNORECASE,
)
_INPUT_REQUEST = re.compile(
    r"^(?:(?:пожалуйста[, ]+)?(?:назовите|укажите|пришлите|перечислите|введите|уточните)\b.*"
    r"(?:\bкотор\w*\s+вы\s+считаете\b|\bваш\w*\s+(?:конкурент|компан|договор|плат[её]ж)\w*\b)"
    r"|(?:какие|какой|какая|какую|каких|что)\b.*\bвас\s+интересу\w*\b)",
    re.IGNORECASE,
)


_COMPETITOR_INPUT = re.compile(
    r"^(?:пожалуйста[, ]+)?(?:назовите|укажите|пришлите|перечислите|напишите|введите|уточните"
    r"|(?:можете|могли бы вы)\s+(?:назвать|указать|перечислить|написать))\b",
    re.IGNORECASE,
)


def is_competitor_invite(text: str) -> bool:
    """Помощник просит человека сообщить названия, а не наоборот."""
    text = " ".join(text.split())
    return ("конкурент" in text.casefold() and bool(_COMPETITOR_INPUT.match(text))
            and bool(_ASSISTANT_OFFER.search(text) or _INPUT_REQUEST.search(text)))


def suggested_questions(values: object, *, general: bool = False) -> list[str]:
    if not isinstance(values, list):
        return []
    result: list[str] = []
    seen = set()
    for value in values:
        if not isinstance(value, str):
            continue
        text = " ".join(value.split())
        if not text or len(text) > 4000:
            continue
        if general and is_competitor_invite(text):
            text = ENTER_COMPETITORS
        elif _ASSISTANT_OFFER.search(text) or _INPUT_REQUEST.search(text):
            continue
        key = text.casefold()
        if key not in seen:
            result.append(text)
            seen.add(key)
        if len(result) == 4:
            break
    return result
