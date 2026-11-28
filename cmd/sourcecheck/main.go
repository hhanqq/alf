// sourcecheck inspects the configured publisher responses without a database or ML calls.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alf/internal/collector"
)

func main() {
	path := flag.String("sources", "seed/news_sources.json", "Publisher manifest; only enabled entries are checked")
	flag.Parse()
	entries, err := collector.LoadSources(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	started := time.Now().UTC()
	results := collector.ProbeSources(ctx, entries, collector.ProbeUserAgent)
	healthy := 0
	for _, result := range results {
		if result.FeedValid && result.Error == "" {
			healthy++
		}
	}
	report := struct {
		CheckedAt  time.Time               `json:"checked_at"`
		Manifest   string                  `json:"manifest"`
		Configured int                     `json:"configured"`
		Checked    int                     `json:"checked"`
		Healthy    int                     `json:"healthy"`
		Failed     int                     `json:"failed"`
		Sources    []collector.SourceProbe `json:"sources"`
	}{started, *path, len(entries), len(results), healthy, len(results) - healthy, results}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if report.Failed > 0 {
		os.Exit(1)
	}
}
