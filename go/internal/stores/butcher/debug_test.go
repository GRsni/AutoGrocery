package butcher

import (
	"fmt"
	"testing"
)

func TestDebugGetItemData(t *testing.T) {
	line := " 1 500kg 3 750 5 625"
	qty, price, itemTotal, err := getItemData(line)
	if err != nil {
		t.Fatalf("getItemData() returned error: %v", err)
	}
	fmt.Printf("DEBUG: qty=%.6f, price=%.6f, itemTotal=%.6f\n", qty, price, itemTotal)
	fmt.Printf("DEBUG: qty*price=%.6f\n", qty*price)
}