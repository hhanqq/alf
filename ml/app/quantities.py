"""Числовые основания утверждений: даты, величины и явно показанные расчёты."""
import re
from decimal import Decimal

MONTHS = ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября",
          "декабря"]
_VALUE = r"[+−-]?(?:\d{1,3}(?:[ \u00a0\u202f]\d{3})+(?!\d)|\d+)(?:[.,]\d+)?"
_POINTS = r"(?:п\.\s*п\.|процентн\w*\s+пункт\w*\b)"
_PERCENT = r"(?:%|pct\b|процент(?:а|ов|ы|у|ам|ами|ах)?\b)"
_RUB = r"(?:(?:тыс|млн|млрд)\.?\s*)?(?:₽|руб(?:\.(?!\w)|\b)|рубл(?:ь|я|ей|ях)\b|RUB\b)"
_NUMERIC_EVIDENCE = re.compile(
    r"(?P<iso>\b\d{4}-\d{2}-\d{2}(?!\d))|(?P<local>\b\d{1,2}\.\d{1,2}\.\d{4}\b)"
    rf"|(?P<written>\b\d{{1,2}}\s+(?:{'|'.join(MONTHS)})\b(?:\s+\d{{4}}\b)?)"
    rf"|(?P<value>{_VALUE})(?:\s*[–-]\s*(?P<end>{_VALUE}))?"
    rf"(?:\s*(?:(?P<points>{_POINTS})|(?P<percent>{_PERCENT})|(?P<rub>{_RUB})))?", re.I,
)


def quantity(raw: str, unit: str) -> tuple[Decimal, str]:
    value = Decimal("".join(raw.split()).replace("−", "-").replace(",", "."))
    if re.fullmatch(_PERCENT, unit, re.I):
        return value, "%"
    if re.fullmatch(_POINTS, unit, re.I):
        return value, " п.п."
    if unit:
        for prefix, power in (("тыс", 3), ("млн", 6), ("млрд", 9)):
            if unit.lower().startswith(prefix):
                value = value.scaleb(power)
                break
        return value, " ₽"
    return value, ""


def key(value: Decimal, unit: str) -> str:
    digits = format(value, "f") if value else "0"
    if "." in digits:
        digits = digits.rstrip("0").rstrip(".")
    return digits + unit


# Только выражения с названными единицами и явной операцией. Результат
# подтверждает это вхождение, а не любую такую же цифру в остальном тексте.
_UNIT = rf"(?:{_POINTS}|{_PERCENT}|{_RUB})"


def _operand(name: str) -> str:
    return rf"(?P<{name}>{_VALUE})\s*(?P<{name}_unit>{_UNIT})"


_LEFT, _RIGHT, _RESULT = (_operand(name) for name in ("left", "right", "result"))
_EQUATION = re.compile(
    rf"(?<![\w.,]){_LEFT}\s*(?P<op>[−-]|/)\s*{_RIGHT}"
    rf"(?:\s*(?P<percent_factor>[×*]\s*100))?\s*(?P<equals>[=≈])\s*{_RESULT}", re.I)
_PAIR = rf"\bс\s+(?P<left>{_VALUE})(?:\s*(?P<left_unit>{_UNIT}))?\s+до\s+{_RIGHT}"
_SOURCE_PAIR = re.compile(_PAIR, re.I)
_UP = r"рост|вырос\w*|выраст\w*|повыс\w*|увелич\w*|подорож\w*"
_DOWN = r"снижени[ея]|сниз\w*|снижа\w*|сократ\w*|упал\w*|падени[ея]|подешев\w*"
_CHANGE = re.compile(
    rf"(?:(?P<up>\b(?:{_UP}))\s+|(?P<down>\b(?:{_DOWN}))\s+)?{_PAIR}"
    rf"(?:\s*\(\s*|,?\s+(?:то есть\s+)?(?P<magnitude>на)\s+)(?P<approx>≈\s*)?{_RESULT}\s*\)?", re.I)
_MOVEMENT = re.compile(
    rf"\b(?:(?P<up>{_UP})|(?P<down>{_DOWN}))\s+(?:на|составил[аои]?)\s+{_RESULT}", re.I)


def _pair_values(m):
    return (quantity(m["left"], m["left_unit"] or m["right_unit"]),
            quantity(m["right"], m["right_unit"]))


def numbers(text: str, *, evidence: bool = False) -> set[str]:
    """Ключи доказательств: целая дата или нормализованное число с указанной единицей."""
    out = set()
    text = text or ""
    if evidence:
        for pair in _SOURCE_PAIR.finditer(text):
            a, b = _pair_values(pair)
            out.update((key(*a), key(*b), f"с {key(*a)} до {key(*b)}"))
            old, unit = a
            new, new_unit = b
            if unit != new_unit or old == new:
                continue
            delta = abs(new - old)
            direction = "рост" if new > old else "снижение"
            out.add(f"{direction} на {key(delta, ' п.п.' if unit == '%' else unit)}")
            if old > 0:
                out.add(f"{direction} на {key(delta * 100 / old, '%')}")

    def movement(m):
        value, unit = quantity(m["result"], m["result_unit"])
        direction = "рост" if m["up"] else "снижение"
        out.add(f"{direction} на {key(value, unit)}")
        return " "

    for m in _NUMERIC_EVIDENCE.finditer(_MOVEMENT.sub(movement, text)):
        if m["iso"] or m["local"] or m["written"]:
            if m["iso"]:
                year, month, day = m["iso"].split("-")
            elif m["local"]:
                day, month, year = m["local"].split(".")
            else:
                day, month_name, *years = m["written"].lower().split()
                month = str(MONTHS.index(month_name) + 1)
                year = years[0] if years else ""
            month_day = f"{day.zfill(2)}.{month.zfill(2)}."
            if year:
                out.add(f"{year}-{month.zfill(2)}-{day.zfill(2)}")
                if evidence:
                    out.update((month_day, year))
            else:
                out.add(month_day)
        else:
            unit = m[m.lastgroup] if m.lastgroup in ("points", "percent", "rub") else ""
            for raw in (m["value"], m["end"]):
                if raw is not None:
                    value, symbol = quantity(raw, unit)
                    out.add(key(value, symbol))
                    if evidence and symbol:
                        out.add(key(value, ""))
    return out


def check_calculations(text: str, allowed: set[str]) -> tuple[str, set[str]]:
    missing = set()

    def check(m: re.Match) -> str:
        (a, a_unit), (b, b_unit) = _pair_values(m)
        result, unit = quantity(m["result"], m["result_unit"])
        missing.update({key(a, a_unit), key(b, b_unit)} - allowed)
        expected = None
        if a_unit == b_unit:
            delta_unit = " п.п." if a_unit == "%" else a_unit
            if m.re is _CHANGE:
                pair = f"с {key(a, a_unit)} до {key(b, b_unit)}"
                if any(item.startswith("с ") for item in allowed) and pair not in allowed:
                    missing.add(pair)
                if (m["up"] and b <= a) or (m["down"] and b >= a):
                    missing.add("неверное направление: " + m[0])
                if unit == delta_unit:
                    expected = b - a
                elif unit == "%" and a > 0:
                    expected = (b - a) * 100 / a
            elif m["op"] == "/":
                if unit == "%" and b != 0:
                    expected = a * 100 / b
            elif not m["percent_factor"] and unit == delta_unit:
                expected = a - b
        if m.re is _CHANGE and expected is not None and m["down"] and m["magnitude"] and result >= 0:
            expected = -expected
        approximate = m["approx"] if m.re is _CHANGE else m["equals"] == "≈"
        if expected is not None and approximate:
            try:
                expected = expected.quantize(result)
            except ArithmeticError:
                expected = None
        if expected is None or result != expected:
            missing.add("неверный расчёт: " + m[0])
        return " "

    text = _EQUATION.sub(check, text)
    return _CHANGE.sub(check, text), missing
