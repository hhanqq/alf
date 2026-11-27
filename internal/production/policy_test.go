package production

import (
	"strings"
	"testing"
)

func TestModelAllowedRejectsTemplateAndUnattributedResults(t *testing.T) {
	for _, model := range []string{"", " ", "rules-stub", "RULES-FALLBACK", "mock", "demo-model", "prefilter", "rules-v1:budget", "provider/rules/model"} {
		if ModelAllowed(model) {
			t.Errorf("allowed template model %q", model)
		}
	}
	for _, model := range []string{"deepseek/deepseek-v4.1-flash", "z-ai/glm-5.3-flash", "rank-v5", "m"} {
		if !ModelAllowed(model) {
			t.Errorf("rejected real model/prompt %q", model)
		}
	}
}

func TestSQLPolicyDoesNotExcludeManualSourceKind(t *testing.T) {
	sql := NewsSQL("n")
	if !strings.Contains(sql, "n.source_id <> 'demo'") || !strings.Contains(sql, "lower(n.url)") || strings.Contains(sql, "kind") {
		t.Fatalf("wrong news policy: %s", sql)
	}
	if got := ModelSQL("i.model"); !strings.Contains(got, LegacyModelPattern) || !strings.Contains(got, "coalesce(i.model,'')") {
		t.Fatalf("wrong model policy: %s", got)
	}
}
