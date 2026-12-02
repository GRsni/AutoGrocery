package dia

import (
	"fmt"
	"sync"
	"time"

	"github.com/go-rod/rod"
)

// mockPage implements DiaPage for testing with canned responses.
type mockPage struct {
	mu          sync.RWMutex
	hasMap      map[string]pageHasResult
	elementMap  map[string]any // stores *rod.Element or DiaElement
	elementsMap map[string][]*rod.Element
	navigateURL string
	closeErr    error
}

type pageHasResult struct {
	found bool
	el    *rod.Element
	err   error
}

// MockPage creates a new mock page ready for test setup.
func MockPage() *mockPage {
	return &mockPage{
		hasMap:      make(map[string]pageHasResult),
		elementMap:  make(map[string]any),
		elementsMap: make(map[string][]*rod.Element),
	}
}

// SetHas configures what Has(selector) returns on this page.
func (m *mockPage) SetHas(selector string, found bool, el *rod.Element, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hasMap[selector] = pageHasResult{found, el, err}
}

// SetMustElement configures what MustElement(selector) returns.
func (m *mockPage) SetMustElement(selector string, el DiaElement) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.elementMap[selector] = el
}

// SetElements configures what Elements(selector) returns.
func (m *mockPage) SetElements(selector string, els []*rod.Element) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.elementsMap[selector] = els
}

// SetCloseError sets the error returned by Close().
func (m *mockPage) SetCloseError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeErr = err
}

// DiaPage interface implementations — all return nil/stubs since tests
// only exercise the mock's Has/Elements/MustElement methods.
func (m *mockPage) Has(selector string) (bool, *rod.Element, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.hasMap[selector]
	if !ok {
		return false, nil, nil
	}
	return r.found, r.el, r.err
}

func (m *mockPage) MustWaitLoad() *rod.Page        { return nil }
func (m *mockPage) MustWaitIdle() *rod.Page        { return nil }
func (m *mockPage) MustWaitStable() *rod.Page      { return nil }
func (m *mockPage) Timeout(d time.Duration) *rod.Page { return nil }

func (m *mockPage) Element(selector string) (*rod.Element, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	el, ok := m.elementMap[selector]
	if !ok {
		return nil, fmt.Errorf("element not found: %s", selector)
	}
	// Try to get *rod.Element from stored value
	switch e := el.(type) {
	case *rod.Element:
		return e, nil
	default:
		return nil, fmt.Errorf("element not found: %s", selector)
	}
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

// MustElement returns the DiaElement stored for this selector.
// For production *rod.Element values, returns them directly.
// For mock DiaElement values, returns nil (tests should use SetHas instead).
func (m *mockPage) MustElement(selector string) *rod.Element {
	m.mu.RLock()
	defer m.mu.RUnlock()
	el, ok := m.elementMap[selector]
	if !ok {
		return nil
	}
	if re, ok := el.(*rod.Element); ok {
		return re
	}
	// DiaElement stored — return nil since we can't satisfy *rod.Element return type.
	// Tests should use SetHas + Element() for mock elements.
	return nil
}

func (m *mockPage) MustNavigate(url string) *rod.Page {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.navigateURL = url
	return nil
}

func (m *mockPage) Close() error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.closeErr
}

// mockElement implements DiaElement for testing with canned responses.
type mockElement struct {
	text       string
	textErr    error
	hasMap     map[string]elementHasResult
	clickCount int
	hoverCount int
}

type elementHasResult struct {
	found bool
	el    DiaElement
	err   error
}

// MockElement creates a new mock element with the given text content.
func MockElement(text string, textErr error) DiaElement {
	return &mockElement{
		hasMap:  make(map[string]elementHasResult),
		text:    text,
		textErr: textErr,
	}
}

// SetHas configures what Has(selector) returns on this element.
// Deprecated: use SetElement for covariant Element() calls.
func (m *mockElement) SetHas(selector string, found bool, el DiaElement, err error) {
	m.hasMap[selector] = elementHasResult{found, el, err}
}

// SetElement configures what Element(selector) returns on this element.
// This is the preferred mock method for covariant Element() calls in production code.
func (m *mockElement) SetElement(selector string, el DiaElement, err error) {
	m.hasMap[selector] = elementHasResult{false, el, err}
}

// ClickCount returns how many times MustClick() was called.
func (m *mockElement) ClickCount() int {
	return m.clickCount
}

// HoverCount returns how many times Hover() was called.
func (m *mockElement) HoverCount() int {
	return m.hoverCount
}

// DiaElement interface implementations.
func (m *mockElement) Has(selector string) (bool, *rod.Element, error) {
	_ = m.hasMap[selector] // verify selector lookup exists but always return not found
	return false, nil, nil
}

func (m *mockElement) Element(selector string) (DiaElement, error) {
	r, ok := m.hasMap[selector]
	if !ok {
		return nil, fmt.Errorf("element not found: %s", selector)
	}
	return r.el, r.err
}

func (m *mockElement) Hover() error {
	m.hoverCount++
	return nil
}

func (m *mockElement) MustClick() *rod.Element {
	m.clickCount++
	return nil
}

func (m *mockElement) Text() (string, error) {
	return m.text, m.textErr
}
