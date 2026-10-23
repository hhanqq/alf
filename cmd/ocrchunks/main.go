// Команда ocrchunks собирает data/analytics/chunks.json из распознанных страниц аналитики Альфа-Банка.
//
// Вход — каталог с подкаталогом на каждый PDF: page-NN.json (строки OCR с координатами).
// Строки раскладываются по колонкам и абзацам, колонтитулы, дисклеймеры и контакты отбрасываются,
// абзацы склеиваются во фрагменты по 400–1200 символов в пределах страницы.
//
//	go run ./cmd/ocrchunks -in <каталог OCR> -out data/analytics/chunks.json
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"alf/internal/analytics"
)

// defaultMap — каталог OCR → doc_id из seed/analytics.json.
const defaultMap = "policy-rate=keyrate-2026-09-11,inflation=inflation-2026-09-02,consumption=consumption-2026-08-05," +
	"ALFA-7M26=macro-7m26-2026-09-07,macro-1H26=macro-1h26-2026-07-31,FI-strategy=fi-strategy-3q26-2026-07-22," +
	"bond-brief=bond-brief-2026-09-14,gold=gold-2026-08,commodities=steel-2021-04-15"

const (
	minChunk  = 400  // короче — склеиваем со следующим абзацем
	maxChunk  = 1200 // длиннее — режем по предложениям
	dropChunk = 80   // короче — отбрасываем
)

func main() {
	in := flag.String("in", "", "каталог OCR: <каталог документа>/page-NN.json")
	mapping := flag.String("map", defaultMap, "каталог=doc_id через запятую")
	out := flag.String("out", "data/analytics/chunks.json", "файл результата")
	flag.Parse()
	log := slog.Default()

	if *in == "" {
		log.Error("-in is required")
		os.Exit(2)
	}
	docs, err := parseMap(*mapping)
	if err != nil {
		log.Error("parse map", "err", err)
		os.Exit(2)
	}
	var all []analytics.Chunk
	for _, d := range docs {
		chunks, err := docChunks(filepath.Join(*in, d.dir), d.id)
		if err != nil {
			log.Error("build chunks", "dir", d.dir, "err", err)
			os.Exit(1)
		}
		log.Info("document", "dir", d.dir, "doc_id", d.id, "chunks", len(chunks))
		all = append(all, chunks...)
	}
	if err := os.WriteFile(*out, encode(all), 0o644); err != nil {
		log.Error("write", "err", err)
		os.Exit(1)
	}
	log.Info("chunks written", "file", *out, "chunks", len(all))
}

type docDir struct{ dir, id string }

func parseMap(s string) ([]docDir, error) {
	var out []docDir
	for pair := range strings.SplitSeq(s, ",") {
		dir, id, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || dir == "" || id == "" {
			return nil, fmt.Errorf("bad pair %q, want dir=doc_id", pair)
		}
		out = append(out, docDir{dir, id})
	}
	return out, nil
}

// encode — по фрагменту на строку: изменения файла читаются в diff.
func encode(chunks []analytics.Chunk) []byte {
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, c := range chunks {
		var line bytes.Buffer
		enc := json.NewEncoder(&line)
		enc.SetEscapeHTML(false)
		enc.Encode(c) //nolint:errcheck // строки и числа
		b.Write(bytes.TrimRight(line.Bytes(), "\n"))
		if i < len(chunks)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]\n")
	return b.Bytes()
}

// ocrLine — строка Apple Vision: bbox [x, y, w, h], нормированный, начало координат — левый нижний угол.
type ocrLine struct {
	BBox [4]float64 `json:"bbox"`
	Text string     `json:"text"`
}

func (l ocrLine) left() float64   { return l.BBox[0] }
func (l ocrLine) right() float64  { return l.BBox[0] + l.BBox[2] }
func (l ocrLine) bottom() float64 { return l.BBox[1] }
func (l ocrLine) top() float64    { return l.BBox[1] + l.BBox[3] }
func (l ocrLine) center() float64 { return l.BBox[1] + l.BBox[3]/2 }

type page struct {
	num   int
	lines []ocrLine
}

var pageFile = regexp.MustCompile(`^page-(\d+)\.json$`)

func docChunks(dir, docID string) ([]analytics.Chunk, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var pages []page
	for _, e := range entries {
		m := pageFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var p struct {
			Lines []ocrLine `json:"lines"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		n, _ := strconv.Atoi(m[1])
		pages = append(pages, page{num: n, lines: p.Lines})
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no page-NN.json in %s", dir)
	}
	slices.SortFunc(pages, func(a, b page) int { return cmp.Compare(a.num, b.num) })

	headers := repeatedHeaders(pages)
	var out []analytics.Chunk
	for _, p := range pages {
		if disclaimerPage(p.lines) {
			continue
		}
		lines := slices.DeleteFunc(slices.Clone(p.lines), func(l ocrLine) bool {
			return noiseLine(l.Text) || headers[normalize(l.Text)]
		})
		for _, text := range pack(paragraphs(lines)) {
			out = append(out, analytics.Chunk{DocID: docID, Page: p.num, Kind: kindOf(text), Content: text})
		}
	}
	return out, nil
}

// repeatedHeaders — короткие строки из верхней части страниц, повторяющиеся на трёх и более страницах документа:
// колонтитулы вида «Рынок облигаций», «Альфа Банк».
func repeatedHeaders(pages []page) map[string]bool {
	count := map[string]int{}
	for _, p := range pages {
		seen := map[string]bool{}
		for _, l := range p.lines {
			key := normalize(l.Text)
			if l.bottom() > 0.8 && utf8.RuneCountInString(key) < 60 && !seen[key] {
				seen[key] = true
				count[key]++
			}
		}
	}
	out := map[string]bool{}
	for k, n := range count {
		if n >= 3 {
			out[k] = true
		}
	}
	return out
}

// disclaimerPage — страница «Контакты и дисклеймер»: заголовок в первых строках.
func disclaimerPage(lines []ocrLine) bool {
	for _, l := range lines[:min(3, len(lines))] {
		t := normalize(l.Text)
		if strings.Contains(t, "дисклеймер") || strings.HasPrefix(t, "© альфа-банк") {
			return true
		}
	}
	return false
}

var pageNumber = regexp.MustCompile(`^\d{1,3}$`)

// noiseLine — логотип «А», номер страницы, шапка отдела.
func noiseLine(text string) bool {
	t := normalize(text)
	return t == "" || t == "а" || t == "a" || pageNumber.MatchString(t) || t == "центр макроэкономического анализа"
}

// Начало юридического текста: с этой строки до конца абзаца всё отбрасывается.
var boilerplateStarts = []string{
	"альфа-банк, 2026 г. все права защищены",
	"© альфа-банк",
	"настоящий отчет и содержащаяся",
	"настоящее письмо и содержащаяся",
	"данный материал предназначен",
	"данный материал распространяется исключительно",
	"альфа групп и (или) ее аффилированные лица",
}

// Признаки юридического текста внутри абзаца: такой абзац отбрасывается целиком.
var boilerplateMarks = []string{
	"все права защищены",
	"несанкционированное копирование",
	"не является индивидуальной инвестиционной рекомендацией",
}

func normalize(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), " ")), "ё", "е")
}

func boilerplateStart(row string) bool {
	t := normalize(row)
	return slices.ContainsFunc(boilerplateStarts, func(p string) bool { return strings.HasPrefix(t, p) })
}

func boilerplate(par string) bool {
	t := normalize(par)
	return slices.ContainsFunc(boilerplateMarks, func(m string) bool { return strings.Contains(t, m) })
}

// row — строка текста: фрагменты одной колонки на одной высоте.
type row struct {
	text   string
	bottom float64
}

// paragraphs раскладывает строки страницы по колонкам, строкам и абзацам.
func paragraphs(lines []ocrLine) []string {
	var out []string
	for _, flow := range flows(lines) {
		rows := toRows(flow)
		var cur []row
		flush := func() {
			if par := joinRows(cur); par != "" && !boilerplate(par) {
				out = append(out, par)
			}
			cur = nil
		}
		step := medianStep(rows)
		skip := false
		for i, r := range rows {
			if i > 0 && newParagraph(rows[i-1], r, step) {
				flush()
				skip = false
			}
			if boilerplateStart(r.text) {
				flush()
				skip = true
			}
			if !skip {
				cur = append(cur, r)
			}
		}
		flush()
	}
	return out
}

// flows — потоки текста в порядке чтения. На двухколоночной странице строки между
// строками во всю ширину читаются сначала по левой колонке, затем по правой.
func flows(lines []ocrLine) [][]ocrLine {
	sorted := slices.Clone(lines)
	slices.SortStableFunc(sorted, func(a, b ocrLine) int {
		return cmp.Or(cmp.Compare(b.top(), a.top()), cmp.Compare(a.left(), b.left()))
	})
	if !twoColumns(sorted) {
		return [][]ocrLine{sorted}
	}
	var (
		out         [][]ocrLine
		left, right []ocrLine
		full        []ocrLine
	)
	flushBand := func() {
		for _, f := range [][]ocrLine{left, right} {
			if len(f) > 0 {
				out = append(out, f)
			}
		}
		left, right = nil, nil
	}
	for _, l := range sorted {
		switch {
		case l.right() <= 0.53:
			if len(full) > 0 {
				out, full = append(out, full), nil
			}
			left = append(left, l)
		case l.left() >= 0.47:
			if len(full) > 0 {
				out, full = append(out, full), nil
			}
			right = append(right, l)
		default:
			flushBand()
			full = append(full, l)
		}
	}
	flushBand()
	if len(full) > 0 {
		out = append(out, full)
	}
	return out
}

// twoColumns — заметная доля текста и в левой, и в правой половине при узких строках.
func twoColumns(lines []ocrLine) bool {
	var left, right, total int
	for _, l := range lines {
		n := utf8.RuneCountInString(l.Text)
		total += n
		switch {
		case l.right() <= 0.53:
			left += n
		case l.left() >= 0.47:
			right += n
		}
	}
	return total > 0 && left*4 >= total && right*4 >= total
}

// toRows склеивает фрагменты на одной высоте: OCR дробит строки с выравниванием по ширине на слова.
func toRows(lines []ocrLine) []row {
	var rows []row
	var pieces []ocrLine
	flush := func() {
		if len(pieces) == 0 {
			return
		}
		slices.SortFunc(pieces, func(a, b ocrLine) int { return cmp.Compare(a.left(), b.left()) })
		r := row{bottom: pieces[0].bottom()}
		var texts []string
		for _, p := range pieces {
			texts = append(texts, strings.TrimSpace(p.Text))
			r.bottom = min(r.bottom, p.bottom())
		}
		r.text = strings.Join(texts, " ")
		rows = append(rows, r)
		pieces = nil
	}
	for _, l := range lines {
		if len(pieces) > 0 {
			last := pieces[len(pieces)-1]
			if abs(l.center()-last.center()) >= 0.5*min(l.BBox[3], last.BBox[3]) {
				flush()
			}
		}
		pieces = append(pieces, l)
	}
	flush()
	return rows
}

// medianStep — обычный межстрочный шаг потока.
func medianStep(rows []row) float64 {
	var steps []float64
	for i := 1; i < len(rows); i++ {
		if d := rows[i-1].bottom - rows[i].bottom; d > 0 {
			steps = append(steps, d)
		}
	}
	if len(steps) == 0 {
		return 0
	}
	slices.Sort(steps)
	return steps[len(steps)/2]
}

// newParagraph — увеличенный интервал перед строкой или маркер списка.
func newParagraph(prev, cur row, step float64) bool {
	if strings.HasPrefix(cur.text, "•") || strings.HasPrefix(cur.text, "▪") {
		return true
	}
	return step > 0 && prev.bottom-cur.bottom > 1.6*step
}

func joinRows(rows []row) string {
	var b strings.Builder
	for _, r := range rows {
		t := strings.TrimSpace(r.text)
		if t == "" {
			continue
		}
		if b.Len() > 0 {
			stem, hyphen := strings.CutSuffix(b.String(), "-")
			last, _ := utf8.DecodeLastRuneInString(stem)
			first, _ := utf8.DecodeRuneInString(t)
			// Перенос внутри слова: «пресс-» + «релиза» без пробела; тире « -» — с пробелом.
			if !hyphen || !unicode.IsLetter(last) || !unicode.IsLower(first) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(t)
	}
	return b.String()
}

// pack склеивает абзацы страницы во фрагменты minChunk..maxChunk символов; длинные абзацы режет по предложениям.
func pack(pars []string) []string {
	var pieces []string
	for _, p := range pars {
		if runes(p) <= maxChunk {
			pieces = append(pieces, p)
			continue
		}
		pieces = append(pieces, splitLong(p)...)
	}
	var out []string
	for _, p := range pieces {
		if n := len(out); n > 0 && runes(out[n-1]) < minChunk && runes(out[n-1])+1+runes(p) <= maxChunk {
			out[n-1] += "\n" + p
			continue
		}
		out = append(out, p)
	}
	// Короткий хвост страницы — к предыдущему фрагменту, если помещается.
	if n := len(out); n > 1 && runes(out[n-1]) < minChunk && runes(out[n-2])+1+runes(out[n-1]) <= maxChunk {
		out[n-2] += "\n" + out[n-1]
		out = out[:n-1]
	}
	return slices.DeleteFunc(out, func(s string) bool { return runes(s) < dropChunk })
}

// splitLong режет текст по концам предложений на части не длиннее maxChunk.
func splitLong(s string) []string {
	var out []string
	var cur strings.Builder
	for _, sentence := range sentences(s) {
		if cur.Len() > 0 && runes(cur.String())+1+runes(sentence) > maxChunk {
			out = append(out, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			cur.WriteByte(' ')
		}
		cur.WriteString(sentence)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	// Предложение длиннее maxChunk режем по словам.
	var res []string
	for _, part := range out {
		for runes(part) > maxChunk {
			r := []rune(part)
			cut := maxChunk
			if i := strings.LastIndex(string(r[:maxChunk]), " "); i > 0 {
				cut = utf8.RuneCountInString(string(r[:maxChunk])[:i])
			}
			res = append(res, strings.TrimSpace(string(r[:cut])))
			part = strings.TrimSpace(string(r[cut:]))
		}
		res = append(res, part)
	}
	return res
}

// sentences делит по «. », «! », «? », за которыми идёт заглавная буква, цифра или кавычка.
func sentences(s string) []string {
	var out []string
	start := 0
	r := []rune(s)
	for i := 0; i < len(r)-2; i++ {
		if (r[i] == '.' || r[i] == '!' || r[i] == '?') && r[i+1] == ' ' &&
			(unicode.IsUpper(r[i+2]) || unicode.IsDigit(r[i+2]) || r[i+2] == '«' || r[i+2] == '•') {
			out = append(out, string(r[start:i+1]))
			start = i + 2
		}
	}
	return append(out, string(r[start:]))
}

// kindOf — по доле числовых токенов: подписи рисунков с числами — chart, прочие числовые фрагменты — table.
func kindOf(s string) string {
	var numeric, total int
	for _, f := range strings.Fields(s) {
		total++
		if strings.ContainsFunc(f, unicode.IsDigit) && !hasWord(f) {
			numeric++
		}
	}
	share := float64(numeric) / float64(max(total, 1))
	switch {
	case share >= 0.25 && strings.Contains(s, "Рис."):
		return "chart"
	case share >= 0.4:
		return "table"
	}
	return "text"
}

// hasWord — в токене есть три буквы подряд.
func hasWord(f string) bool {
	n := 0
	for _, r := range f {
		if unicode.IsLetter(r) {
			n++
			if n >= 3 {
				return true
			}
		} else {
			n = 0
		}
	}
	return false
}

func runes(s string) int { return utf8.RuneCountInString(s) }

func abs(x float64) float64 { return max(x, -x) }
