package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"alf/internal/analytics"
)

// line — строка OCR: x, верх строки y (от низа страницы), ширина; высота 0.012.
func line(x, top, w float64, text string) ocrLine {
	return ocrLine{BBox: [4]float64{x, top - 0.012, w, 0.012}, Text: text}
}

func TestParagraphsSingleColumn(t *testing.T) {
	lines := []ocrLine{
		line(0.08, 0.80, 0.85, "Ставка без изменения: ЦБ сохранил ставку"),
		line(0.08, 0.787, 0.85, "на уровне 14%. Пресс-"),
		line(0.08, 0.774, 0.20, "релиз"),
		line(0.40, 0.774, 0.10, "нейтральный -"),
		line(0.60, 0.774, 0.20, "без сигналов."),
		// Увеличенный интервал — новый абзац.
		line(0.08, 0.745, 0.85, "Мы ожидаем паузы на заседании 23 октября."),
		line(0.08, 0.732, 0.85, "• Прогноз на конец 2027 года — 12%."),
		// Юридический текст в подвале страницы.
		line(0.08, 0.10, 0.85, "Альфа-Банк, 2026 г. Все права защищены. Генеральная лицензия"),
		line(0.08, 0.087, 0.85, "являются исключительной собственностью"),
	}
	got := paragraphs(lines)
	want := []string{
		"Ставка без изменения: ЦБ сохранил ставку на уровне 14%. Пресс-релиз нейтральный - без сигналов.",
		"Мы ожидаем паузы на заседании 23 октября.",
		"• Прогноз на конец 2027 года — 12%.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("paragraphs:\n got %q\nwant %q", got, want)
	}
}

func TestParagraphsTwoColumns(t *testing.T) {
	var lines []ocrLine
	lines = append(lines, line(0.05, 0.80, 0.6, "Инфляция за неделю: основные выводы"))
	for i := range 4 {
		top := 0.76 - float64(i)*0.013
		lines = append(lines,
			line(0.05, top, 0.44, "левая"+string(rune('1'+i))),
			line(0.51, top, 0.44, "правая"+string(rune('1'+i))))
	}
	got := paragraphs(lines)
	want := []string{
		"Инфляция за неделю: основные выводы",
		"левая1 левая2 левая3 левая4",
		"правая1 правая2 правая3 правая4",
	}
	if !slices.Equal(got, want) {
		t.Errorf("paragraphs:\n got %q\nwant %q", got, want)
	}
}

func TestBoilerplate(t *testing.T) {
	for _, s := range []string{
		"Настоящий отчёт и содержащаяся в нём информация являются собственностью",
		"Данный материал предназначен АО «Альфа-Банк» для распространения",
		"© Альфа-Банк, 2026 г.",
	} {
		if !boilerplateStart(s) {
			t.Errorf("boilerplateStart(%q) = false", s)
		}
	}
	if !boilerplate("Текст. Несанкционированное копирование запрещено.") {
		t.Error("paragraph with copyright notice must be dropped")
	}
	if boilerplateStart("Альфа-Банк ожидает ставку 14%") || boilerplate("Альфа-Банк ожидает ставку 14%") {
		t.Error("analytics text treated as boilerplate")
	}
	for text, want := range map[string]bool{
		"Контакты и дисклеймер": true, "КОНТАКТЫ И ДИСКЛЕЙМЕР": true, "Контакты/Дисклеймер": true,
		"© Альфа-Банк, 2026 г. Все права защищены.": true, "Ключевая ставка ЦБ РФ": false,
	} {
		if got := disclaimerPage([]ocrLine{line(0.1, 0.9, 0.3, "А"), line(0.1, 0.85, 0.5, text)}); got != want {
			t.Errorf("disclaimerPage(%q) = %v", text, got)
		}
	}
	for text, want := range map[string]bool{"А": true, "A": true, "5": true, "Центр макроэкономического анализа": true, "2026": false, "ВВП": false} {
		if got := noiseLine(text); got != want {
			t.Errorf("noiseLine(%q) = %v", text, got)
		}
	}
}

func TestPack(t *testing.T) {
	sentence := "Банк ожидает сохранения ставки на текущем уровне до конца года. "
	long := strings.TrimSpace(strings.Repeat(sentence, 40)) // ~2600 символов
	got := pack([]string{"Заголовок раздела", "Короткий абзац о ставке ЦБ.", long, "хвост"})

	for _, c := range got {
		if n := runes(c); n > maxChunk || n < dropChunk {
			t.Errorf("chunk of %d runes: %.60q", n, c)
		}
	}
	if len(got) < 3 {
		t.Fatalf("long paragraph not split: %d chunks", len(got))
	}
	if !strings.HasPrefix(got[0], "Заголовок раздела\nКороткий абзац о ставке ЦБ.\n") {
		t.Errorf("short paragraphs not merged: %.80q", got[0])
	}
	if strings.Contains(strings.Join(got, " "), "хвост") && !strings.HasSuffix(got[len(got)-1], "\nхвост") {
		t.Errorf("tail not merged into last chunk: %.80q", got[len(got)-1])
	}
	if got := pack([]string{"слишком коротко"}); len(got) != 0 {
		t.Errorf("tiny chunk kept: %q", got)
	}
}

func TestKindOf(t *testing.T) {
	for text, want := range map[string]string{
		"Банк ожидает сохранения ставки 14% до конца 2026 года.":                             "text",
		"Инфляция 3,0% 4,9% 8,4% 7,5% 5,5% Ставка 6,3% 4,3% 8,5% 14,0% 12,0%":                "table",
		"Рис. 5: Прирост кредитного портфеля, % м/м 1,6% 1,4% 1,2% 1,0% 0,8% 0,6% 0,4% 0,2%": "chart",
	} {
		if got := kindOf(text); got != want {
			t.Errorf("kindOf(%q) = %s, want %s", text, got, want)
		}
	}
}

func TestDocChunks(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, lines ...ocrLine) {
		raw, _ := json.Marshal(map[string]any{"lines": lines})
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text := strings.Repeat("Банк ожидает сохранения ключевой ставки на уровне 14% до конца года. ", 8)
	write("page-01.json", line(0.1, 0.95, 0.3, "Рынок облигаций"), line(0.1, 0.8, 0.85, text))
	write("page-02.json", line(0.1, 0.95, 0.3, "Рынок облигаций"), line(0.1, 0.8, 0.85, "Второй раздел. "+text))
	write("page-03.json", line(0.1, 0.95, 0.3, "Рынок облигаций"), line(0.1, 0.8, 0.85, "Третий раздел. "+text))
	write("page-04.json", line(0.1, 0.95, 0.3, "Контакты и дисклеймер"), line(0.1, 0.8, 0.85, text))

	got, err := docChunks(dir, "doc")
	if err != nil {
		t.Fatal(err)
	}
	var pages []int
	for _, c := range got {
		pages = append(pages, c.Page)
		if c.DocID != "doc" || c.Kind != "text" || strings.Contains(c.Content, "Рынок облигаций") {
			t.Errorf("chunk = %+v", c)
		}
	}
	if !slices.Equal(pages, []int{1, 2, 3}) {
		t.Errorf("pages = %v, want 1..3 without the disclaimer page", pages)
	}

	var back []analytics.Chunk
	if err := json.Unmarshal(encode(got), &back); err != nil || len(back) != len(got) {
		t.Errorf("encode round trip: %d chunks, err %v", len(back), err)
	}
}
