package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"alf/internal/pipeline"
)

func TestRescoreOnlyRequiresExplicitPositiveInterval(t *testing.T) {
	for _, args := range [][]string{
		{"-rescore-only"},
		{"-rescore-only", "-rescore", "0"},
		{"-rescore-only", "-rescore", "-1h"},
		{"-rescore-only", "-rescore", "invalid"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Fatalf("accepted invalid flags: %v", args)
		}
	}
	opts, err := parseOptions([]string{"-rescore-only", "-rescore", "168h"})
	if err != nil || !opts.rescoreOnly || opts.rescore != 168*time.Hour {
		t.Fatalf("valid rescore-only flags: %+v %v", opts, err)
	}
	ordinary, err := parseOptions(nil)
	if err != nil || ordinary.rescoreOnly || ordinary.rescore != 168*time.Hour {
		t.Fatalf("ordinary defaults changed: %+v %v", ordinary, err)
	}
}

type fakePipeline struct {
	rescoreCalls, queueCalls int
	interval                 time.Duration
	err                      error
	legacyCalls              int
	legacyInterval           time.Duration
	legacyLimit              int
}

func (p *fakePipeline) ReclassifyLegacy(_ context.Context, interval time.Duration, limit int) (pipeline.ReclassifyStats, error) {
	p.legacyCalls++
	p.legacyInterval, p.legacyLimit = interval, limit
	return pipeline.ReclassifyStats{Taken: 2}, p.err
}

func (p *fakePipeline) Rescore(_ context.Context, interval time.Duration) (int, error) {
	p.rescoreCalls++
	p.interval = interval
	return 20, p.err
}

func (p *fakePipeline) RunOnce(context.Context) (pipeline.Stats, error) {
	p.queueCalls++
	return pipeline.Stats{}, nil
}

func TestRescoreOnlyNeverProcessesQueue(t *testing.T) {
	for _, rescoreErr := range []error{nil, errors.New("ranker unavailable")} {
		p := &fakePipeline{err: rescoreErr}
		err := execute(t.Context(), p, options{rescoreOnly: true, rescore: 24 * time.Hour}, slog.New(slog.DiscardHandler))
		if !errors.Is(err, rescoreErr) || p.rescoreCalls != 1 || p.queueCalls != 0 || p.interval != 24*time.Hour {
			t.Fatalf("rescore-only: err=%v rescores=%d queue=%d interval=%v", err, p.rescoreCalls, p.queueCalls, p.interval)
		}
	}
}

func TestLegacyRequiresExplicitBounds(t *testing.T) {
	for _, args := range [][]string{
		{"-reclassify-legacy", "168h"}, {"-reclassify-limit", "300"},
		{"-reclassify-legacy", "0", "-reclassify-limit", "300"},
		{"-reclassify-legacy", "-1h", "-reclassify-limit", "300"},
		{"-reclassify-legacy", "168h", "-reclassify-limit", "0"},
		{"-reclassify-legacy", "168h", "-reclassify-limit", "-1"},
		{"-reclassify-legacy", "168h", "-reclassify-limit", "300", "-rescore", "24h"},
		{"-reclassify-legacy", "168h", "-reclassify-limit", "300", "-rescore-only", "-rescore", "24h"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Fatalf("accepted unsafe legacy flags: %v", args)
		}
	}
	opts, err := parseOptions([]string{"-reclassify-legacy", "168h", "-reclassify-limit", "300"})
	if err != nil || opts.reclassifyLegacy != 168*time.Hour || opts.reclassifyLimit != 300 {
		t.Fatalf("legacy options: %+v, %v", opts, err)
	}
	ordinary, err := parseOptions(nil)
	if err != nil || ordinary.reclassifyLegacy != 0 || ordinary.reclassifyLimit != 0 {
		t.Fatalf("reclassification enabled implicitly: %+v, %v", ordinary, err)
	}
}

func TestLegacyModeNeverRescoresOrDrainsQueue(t *testing.T) {
	for _, mlErr := range []error{nil, errors.New("ML budget exhausted")} {
		p := &fakePipeline{err: mlErr}
		opts, err := parseOptions([]string{"-reclassify-legacy", "168h", "-reclassify-limit", "300"})
		if err != nil {
			t.Fatal(err)
		}
		err = execute(t.Context(), p, opts, slog.New(slog.DiscardHandler))
		if !errors.Is(err, mlErr) || p.legacyCalls != 1 || p.rescoreCalls != 0 || p.queueCalls != 0 ||
			p.legacyInterval != 168*time.Hour || p.legacyLimit != 300 {
			t.Fatalf("legacy mode: err=%v, pipeline=%+v", err, p)
		}
	}
}
