package importer

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// FileStats — качество одного входного файла.
type FileStats struct {
	Rows     int            `json:"rows"`
	Rejected int            `json:"rejected"`               // строки, которые нельзя загрузить
	Nulled   map[string]int `json:"nulled_values,omitzero"` // невалидные значения, заменённые на NULL

	RevenuePlaceholders int `json:"revenue_placeholders,omitzero"` // REVENUE_COMPANY = 1000 («нет данных») → NULL
}

func (s *FileStats) null(col string) {
	if s.Nulled == nil {
		s.Nulled = map[string]int{}
	}
	s.Nulled[col]++
}

// csvFile читает CSV кейса: разделитель ';', первая строка — заголовок.
type csvFile struct {
	r     *csv.Reader
	index map[string]int
	stats *FileStats
}

func newCSVFile(src io.Reader, stats *FileStats, required ...string) (*csvFile, error) {
	r := csv.NewReader(src)
	r.Comma = ';'
	r.ReuseRecord = true

	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	index := make(map[string]int, len(header))
	for i, name := range header {
		index[strings.TrimPrefix(strings.TrimSpace(name), string(rune(0xFEFF)))] = i
	}
	for _, col := range required {
		if _, ok := index[col]; !ok {
			return nil, fmt.Errorf("column %s not found in header", col)
		}
	}
	r.FieldsPerRecord = len(header)

	return &csvFile{r: r, index: index, stats: stats}, nil
}

// next возвращает следующую разобранную запись или io.EOF.
// Битые строки (неверное число полей, кавычки) учитываются в Rejected и пропускаются.
func (f *csvFile) next() (record, error) {
	for {
		fields, err := f.r.Read()
		if err == io.EOF {
			return record{}, io.EOF
		}
		f.stats.Rows++
		if _, ok := errors.AsType[*csv.ParseError](err); ok {
			f.stats.Rejected++
			continue
		}
		if err != nil {
			return record{}, err
		}
		return record{fields: fields, index: f.index, stats: f.stats}, nil
	}
}

// record — строка CSV с доступом к полям по имени колонки.
// Методы возвращают значения для COPY: nil означает NULL.
// Невалидное значение превращается в NULL и учитывается в статистике.
type record struct {
	fields []string
	index  map[string]int
	stats  *FileStats
}

func (r record) raw(col string) string {
	return strings.TrimSpace(r.fields[r.index[col]])
}

func (r record) text(col string) any {
	if v := r.raw(col); v != "" {
		return v
	}
	return nil
}

// enum — значение из допустимого набора, иначе NULL.
func (r record) enum(col string, allowed ...string) any {
	v := r.raw(col)
	if v == "" {
		return nil
	}
	if !slices.Contains(allowed, v) {
		r.stats.null(col)
		return nil
	}
	return v
}

// flag разбирает признаки вида 0.0 / 1.0.
func (r record) flag(col string) any {
	switch r.raw(col) {
	case "":
		return nil
	case "0", "0.0":
		return false
	case "1", "1.0":
		return true
	default:
		r.stats.null(col)
		return nil
	}
}

func (r record) number(col string) any {
	v, ok := parseNumber(r.raw(col))
	if !ok {
		r.stats.null(col)
		return nil
	}
	if v == nil {
		return nil
	}
	return *v
}

// revenuePlaceholder — технический заполнитель выручки в выгрузке: 1000 означает «нет данных».
const revenuePlaceholder = 1000.0

// revenue — выручка; заполнитель 1000 становится NULL и учитывается отдельно от невалидных значений.
func (r record) revenue(col string) any {
	v := r.number(col)
	if v == any(revenuePlaceholder) {
		r.stats.RevenuePlaceholders++
		return nil
	}
	return v
}

// okvedDivision — раздел ОКВЭД2 верхнего уровня (две первые цифры): "46.51" → 46, "41.2" → 41.
func (r record) okvedDivision(col string) any {
	v := r.raw(col)
	if v == "" {
		return nil
	}
	head, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(head)
	if err != nil || n < 1 || n > 99 {
		r.stats.null(col)
		return nil
	}
	return int16(n)
}

// list разбирает перечисление через запятую: "КИТАЙ, ТУРЦИЯ" → [КИТАЙ ТУРЦИЯ], без повторов.
func (r record) list(col string) []string {
	out := []string{}
	for item := range strings.SplitSeq(r.raw(col), ",") {
		item = strings.ToUpper(strings.TrimSpace(item))
		if item != "" && !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
}

// parseNumber: пустая строка — (nil, true), мусор — (nil, false).
func parseNumber(s string) (*float64, bool) {
	if s == "" {
		return nil, true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, false
	}
	return &v, true
}

// validID проверяет синтетический идентификатор вида U_123 / F_123.
func validID(s, prefix string) bool {
	digits, ok := strings.CutPrefix(s, prefix)
	if !ok || digits == "" {
		return false
	}
	_, err := strconv.ParseUint(digits, 10, 64)
	return err == nil
}
