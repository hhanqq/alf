// Package contracts exposes the reviewed product requirements used during analysis.
package contracts

import (
	_ "embed"
	"encoding/json"
)

//go:embed paid-products.json
var catalogue []byte

// Only products with a defined paid mechanism and eligibility criteria can be recommended.
var PaidProductRules = func() map[string]string {
	var entries map[string]struct{ Title, Condition, Payment string }
	if err := json.Unmarshal(catalogue, &entries); err != nil {
		panic(err)
	}
	rules := make(map[string]string)
	for id, offer := range entries {
		if offer.Condition != "" && offer.Payment != "" {
			rules[id] = offer.Title + ". " + offer.Condition
		}
	}
	return rules
}()
