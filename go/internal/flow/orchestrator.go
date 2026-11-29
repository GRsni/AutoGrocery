package flow

import (
	"autoGrocery/utils"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/adrg/strutil"
	"github.com/adrg/strutil/metrics"
)

type StoreItem struct {
	Price float64 `json:"price"`
}

type Listable interface {
	ToNameList() []string
	ToPriceList() []float64
}

type StoreItems map[string]StoreItem

func (items StoreItems) ToNameList() []string {
	names := make([]string, 0)
	for name := range items {
		names = append(names, name)
	}
	return names
}

func (items StoreItems) ToPriceList() []float64 {
	prices := make([]float64, 0)
	for _, item := range items {
		prices = append(prices, item.Price)
	}
	return prices
}

type Stores map[string]StoreItems

type Match struct {
	Name  string
	Score float64
}

func LoadKnownStoreItems(filePath string) (Stores, error) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("unable to read excluded Ids file: %w", err)
	}
	var items Stores
	if err := json.Unmarshal(b, &items); err != nil {
		slog.Info("Failed to unmarshal excluded ids", "ERROR", err)
		return nil, err
	}

	return items, nil
}

func BestMatch(input string, knownItems StoreItems, threshold float64) (Match, bool) {
	lev := metrics.NewLevenshtein()
	in := utils.Normalize(input)

	best := Match{}
	for k := range knownItems {
		score := strutil.Similarity(in, utils.Normalize(k), lev) // 0..1
		if score > best.Score {
			best = Match{Name: k, Score: score}
		}
	}
	return best, best.Score >= threshold
}

func BestMatchFromStrings(input string, names []string, threshold float64) (Match, bool) {
	lev := metrics.NewLevenshtein()
	in := utils.Normalize(input)

	best := Match{}
	for _, n := range names {
		score := strutil.Similarity(in, utils.Normalize(n), lev) // 0..1
		if score > best.Score {
			best = Match{Name: n, Score: score}
		}
	}
	return best, best.Score >= threshold
}
