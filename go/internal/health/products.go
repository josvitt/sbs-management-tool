package health

import (
	"encoding/json"
	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"math"
	"strings"
	"sync"
)

// products.js: the product registry in public/mib/products.json.

// Product is one product line.
type Product struct {
	Line     string                    `json:"line"`
	Label    string                    `json:"label"`
	DB       string                    `json:"db"`
	Match    []string                  `json:"match"`
	Features map[string]any            `json:"features"`
	Models   map[string]map[string]any `json:"models"`
}

// PoeModel is a model's datasheet PoE budget and port count.
type PoeModel struct{ Watts, Ports any }

var (
	prodMu   sync.Mutex
	prodDir  string
	products []Product
	prodRead bool
)

// SetAppDir names the install folder the registry is read from.
func SetAppDir(dir string) {
	prodMu.Lock()
	prodDir, prodRead = dir, false
	prodMu.Unlock()
}

func registry() []Product {
	prodMu.Lock()
	defer prodMu.Unlock()
	if prodRead {
		return products
	}
	prodRead = true
	var reg struct {
		Products []Product `json:"products"`
	}
	data, err := appfiles.ReadFile(prodDir, "public/mib/products.json")
	if err == nil {
		err = json.Unmarshal(data, &reg)
	}
	if err != nil {
		reg.Products = []Product{{Line: "C1300", Label: "Catalyst 1200/1300", DB: "mib/oid-db.json", Match: []string{"C1300"}, Features: map[string]any{}}}
	}
	products = reg.Products
	return products
}

// modelPoe is products.poeModels().
func modelPoe() map[string]PoeModel {
	out := map[string]PoeModel{}
	for _, p := range registry() {
		for model, m := range p.Models {
			out[model] = PoeModel{m["poeWatts"], m["poePorts"]}
		}
	}
	return out
}

// minRealPseWatts is the smallest PoE budget of any PoE model.
func minRealPseWatts() float64 {
	m := math.Inf(1)
	any := false
	for _, x := range modelPoe() {
		any = true
		m = math.Min(m, jsNumber(x.Watts))
	}
	if !any {
		return 0
	}
	return m
}

// detectProduct is products.detect: the longest match prefix found.
func detectProduct(strs []any) *Product {
	var hay []string
	for _, s := range strs {
		if truthyJS(s) {
			hay = append(hay, strings.ToUpper(jsString(s)))
		}
	}
	var best *Product
	bestLen := -1
	reg := registry()
	for i := range reg {
		for _, m := range reg[i].Match {
			needle := strings.ToUpper(m)
			found := false
			for _, h := range hay {
				if strings.Contains(h, needle) {
					found = true
					break
				}
			}
			if found && len(needle) > bestLen {
				best, bestLen = &reg[i], len(needle)
			}
		}
	}
	return best
}
