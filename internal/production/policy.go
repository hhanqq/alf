// Package production separates actual source data and model output from legacy fixtures.
// It never deletes stored history and deliberately does not classify manual source kind=demo as synthetic.
package production

import (
	"regexp"
	"strings"
)

const LegacyModelPattern = `stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)`

var legacyModel = regexp.MustCompile("(?i)" + LegacyModelPattern)

func ModelAllowed(model string) bool {
	return strings.TrimSpace(model) != "" && !legacyModel.MatchString(model)
}

// NewsSQL accepts only trusted SQL aliases supplied by application code.
func NewsSQL(alias string) string {
	prefix := alias
	if prefix != "" {
		prefix += "."
	}
	return "(" + prefix + "source_id <> 'demo' AND lower(" + prefix + "url) NOT LIKE 'demo:%')"
}

// ModelSQL accepts a trusted text SQL expression, never request input.
func ModelSQL(expr string) string {
	return "(trim(coalesce(" + expr + ",'')) <> '' AND coalesce(" + expr + ",'') !~* '" + LegacyModelPattern + "')"
}
