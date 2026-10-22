// Package cbr загружает открытые данные Банка России: ключевую ставку и официальные курсы.
package cbr

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Point — значение показателя на дату.
type Point struct {
	Indicator string
	Date      time.Time
	Value     float64
}

// Коды валют в справочнике ЦБ.
var currencies = map[string]string{
	"usd_rub": "R01235",
	"eur_rub": "R01239",
	"cny_rub": "R01375",
}

type Client struct {
	http *http.Client
	ua   string
}

func New(userAgent string) *Client {
	return &Client{http: &http.Client{Timeout: 30 * time.Second}, ua: userAgent}
}

// Fetch возвращает ставку и курсы за период.
func (c *Client) Fetch(ctx context.Context, from, to time.Time) ([]Point, error) {
	points, err := c.keyRate(ctx, from, to)
	if err != nil {
		return nil, err
	}
	for indicator, code := range currencies {
		fx, err := c.currency(ctx, indicator, code, from, to)
		if err != nil {
			return nil, err
		}
		points = append(points, fx...)
	}
	return points, nil
}

var keyRateRe = regexp.MustCompile(`<DT>([0-9-]{10})[^<]*</DT>\s*<Rate>([0-9.]+)</Rate>`)

func (c *Client) keyRate(ctx context.Context, from, to time.Time) ([]Point, error) {
	body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
  <soap12:Body>
    <KeyRate xmlns="http://web.cbr.ru/"><fromDate>%s</fromDate><ToDate>%s</ToDate></KeyRate>
  </soap12:Body>
</soap12:Envelope>`, from.Format(time.DateOnly), to.Format(time.DateOnly))

	raw, err := c.do(ctx, http.MethodPost, "https://www.cbr.ru/DailyInfoWebServ/DailyInfo.asmx", body,
		"application/soap+xml; charset=utf-8")
	if err != nil {
		return nil, fmt.Errorf("key rate: %w", err)
	}
	var out []Point
	for _, m := range keyRateRe.FindAllStringSubmatch(raw, -1) {
		date, err1 := time.Parse(time.DateOnly, m[1])
		value, err2 := strconv.ParseFloat(m[2], 64)
		if err1 == nil && err2 == nil {
			out = append(out, Point{Indicator: "key_rate", Date: date, Value: value})
		}
	}
	return out, nil
}

var recordRe = regexp.MustCompile(`<Record Date="(\d{2}\.\d{2}\.\d{4})"[^>]*>.*?<VunitRate>([0-9,]+)</VunitRate>`)

func (c *Client) currency(ctx context.Context, indicator, code string, from, to time.Time) ([]Point, error) {
	u := fmt.Sprintf("https://www.cbr.ru/scripts/XML_dynamic.asp?date_req1=%s&date_req2=%s&VAL_NM_RQ=%s",
		from.Format("02/01/2006"), to.Format("02/01/2006"), code)
	raw, err := c.do(ctx, http.MethodGet, u, "", "")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", indicator, err)
	}
	var out []Point
	for _, m := range recordRe.FindAllStringSubmatch(raw, -1) {
		date, err1 := time.Parse("02.01.2006", m[1])
		value, err2 := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", "."), 64)
		if err1 == nil && err2 == nil {
			out = append(out, Point{Indicator: indicator, Date: date, Value: value})
		}
	}
	return out, nil
}

func (c *Client) do(ctx context.Context, method, url, body, contentType string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.ua)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	return string(raw), nil
}
