package carrefour

import (
	"fmt"
	"sync"
	"time"

	"autoGrocery/pkg/scraper"

	"github.com/go-rod/rod"
)

// mockPage implements CarrefourPage for testing with canned responses.
type mockPage struct {
	mu          sync.RWMutex
	hasMap      map[string]pageHasResult
	elementMap  map[string]*rod.Element
	elementsMap map[string][]*rod.Element
	navigateURL string
}

type pageHasResult struct {
	found bool
	el    any // *rod.Element or mock element — asserted on read
	err   error
}

// MockPage creates a new mock page ready for test setup.
func MockPage() *mockPage {
	return &mockPage{
		hasMap:      make(map[string]pageHasResult),
		elementMap:  make(map[string]*rod.Element),
		elementsMap: make(map[string][]*rod.Element),
	}
}

// SetHas configures what Has(selector) returns on this page.
func (m *mockPage) SetHas(selector string, found bool, el scraper.ScraperChild, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hasMap[selector] = pageHasResult{found, el, err}
}

// SetMustElement configures what MustElement(selector) returns.
func (m *mockPage) SetMustElement(selector string, el scraper.ScraperChild) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if re, ok := el.(*rod.Element); ok {
		m.elementMap[selector] = re
	} else {
		m.elementMap[selector] = nil
	}
}

// SetElements configures what Elements(selector) returns.
func (m *mockPage) SetElements(selector string, els []*rod.Element) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.elementsMap[selector] = els
}

// CarrefourPage interface implementations — all return nil/stubs since tests
// only exercise the mock's Has/Elements/MustElement methods.
func (m *mockPage) Has(selector string) (bool, *rod.Element, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.hasMap[selector]
	if !ok {
		return false, nil, nil
	}
	var el *rod.Element
	if re, ok := r.el.(*rod.Element); ok {
		el = re
	}
	return r.found, el, r.err
}

func (m *mockPage) HasR(selector, text string) (bool, *rod.Element, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.hasMap[selector]
	if !ok {
		return false, nil, nil
	}
	var el *rod.Element
	if re, ok := r.el.(*rod.Element); ok {
		el = re
	}
	return r.found, el, r.err
}

func (m *mockPage) Element(selector string) (*rod.Element, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	el, ok := m.elementMap[selector]
	if !ok {
		return nil, fmt.Errorf("element not found: %s", selector)
	}
	return el, nil
}

func (m *mockPage) ElementR(selector, text string) (*rod.Element, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	el, ok := m.elementMap[selector]
	if !ok {
		return nil, fmt.Errorf("element not found: %s", selector)
	}
	return el, nil
}

func (m *mockPage) MustElement(selector string) *rod.Element {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.elementMap[selector]
}

func (m *mockPage) Elements(selector string) (rod.Elements, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	els, ok := m.elementsMap[selector]
	if !ok || len(els) == 0 {
		return rod.Elements{}, nil
	}
	result := make(rod.Elements, len(els))
	return result, nil
}

func (m *mockPage) MustElements(selector string) rod.Elements {
	m.mu.RLock()
	defer m.mu.RUnlock()
	els, ok := m.elementsMap[selector]
	if !ok || len(els) == 0 {
		return rod.Elements{}
	}
	result := make(rod.Elements, len(els))
	return result
}

func (m *mockPage) MustWaitLoad() *rod.Page        { return nil }
func (m *mockPage) MustWaitIdle() *rod.Page         { return nil }
func (m *mockPage) MustWaitStable() *rod.Page       { return nil }
func (m *mockPage) Timeout(d time.Duration) *rod.Page { return nil }

// mockElement implements CarrefourElement for testing with canned responses.
type mockElement struct {
	text       string
	textErr    error
	hasMap     map[string]elementHasResult
	clickCount int
	hoverCount int
}

type elementHasResult struct {
	found bool
	el    any // *rod.Element or mock element — asserted on read
	err   error
}

// MockElement creates a new mock element with the given text content.
func MockElement(text string, textErr error) CarrefourElement {
	return &mockElement{
		hasMap:  make(map[string]elementHasResult),
		text:    text,
		textErr: textErr,
	}
}

// SetHas configures what Has(selector) returns on this element.
func (m *mockElement) SetHas(selector string, found bool, el scraper.ScraperChild, err error) {
	m.hasMap[selector] = elementHasResult{found, el, err}
}

// ClickCount returns how many times MustClick() was called.
func (m *mockElement) ClickCount() int {
	return m.clickCount
}

// HoverCount returns how many times Hover() was called.
func (m *mockElement) HoverCount() int {
	return m.hoverCount
}

// CarrefourElement interface implementations.
func (m *mockElement) Has(selector string) (bool, *rod.Element, error) {
	r, ok := m.hasMap[selector]
	if !ok {
		return false, nil, nil
	}
	var el *rod.Element
	if re, ok := r.el.(*rod.Element); ok {
		el = re
	}
	return r.found, el, r.err
}

func (m *mockElement) Hover() error {
	m.hoverCount++
	return nil
}

func (m *mockElement) MustClick() *rod.Element {
	m.clickCount++
	return nil
}

func (m *mockElement) MustText() (string, error) {
	return m.text, m.textErr
}

func (m *mockElement) Text() (string, error) {
	return m.text, m.textErr
}

func (m *mockElement) Element(selector string) (*rod.Element, error) {
	r, ok := m.hasMap[selector]
	if !ok {
		return nil, nil
	}
	var el *rod.Element
	if re, ok := r.el.(*rod.Element); ok {
		el = re
	}
	return el, nil
}
