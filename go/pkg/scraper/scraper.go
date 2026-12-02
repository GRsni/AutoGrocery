package scraper

import (
	"time"

	"github.com/go-rod/rod"
)

// ScraperPage is the common interface for all store scraping functions.
type ScraperPage interface {
	Has(selector string) (bool, *rod.Element, error)
	Element(selector string) (*rod.Element, error)
	MustElement(selector string) *rod.Element
	Elements(selector string) (rod.Elements, error)
	MustWaitLoad() *rod.Page
	MustWaitIdle() *rod.Page
	MustWaitStable() *rod.Page
	Timeout(d time.Duration) *rod.Page
}

// ScraperElement is the common interface for all item-parsing functions.
type ScraperElement interface {
	Has(selector string) (bool, *rod.Element, error)
	Element(selector string) (*rod.Element, error)
	Hover() error
	MustClick() *rod.Element
	Text() (string, error)
}

// ScraperChild is a minimal element interface for mock setup.
// Both *rod.Element and mock elements satisfy this, enabling SetHas/SetMustElement
// to accept either real or mock child elements without type assertions in tests.
type ScraperChild interface {
	Has(selector string) (bool, *rod.Element, error)
	Element(selector string) (*rod.Element, error)
	Hover() error
	MustClick() *rod.Element
	Text() (string, error)
}

