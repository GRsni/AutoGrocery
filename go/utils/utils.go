package utils

import (
	"autoGrocery/pkg/constants"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const epsilon = 1e-5

func FloatsEqual(a, b float64) bool {
	return FloatsEqualWithDelta(a, b, epsilon)
}

func FloatsEqualWithDelta(a, b float64, delta float64) bool {
	return math.Abs(a-b) < delta
}

func round(num float64) int {
	return int(num + math.Copysign(0.5, num))
}

func ToFixed(num float64, precision int) float64 {
	output := math.Pow(10, float64(precision))
	return float64(math.Round(num*output)) / output
}

func ToCents(x float64) int64 {
	x = math.Round(x*1e6) / 1e6 // strip float noise
	return int64(math.Round(x * 100))
}

func Average(nums []float64) float64 {
	sum := 0.0
	for _, num := range nums {
		sum += num
	}
	return sum / float64(len(nums))
}

func StringToFloat(str string, precision int) float64 {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(str, ",", ".")), 32)
	if err != nil {
		slog.Debug("Unable to parse float from input string: " + str)
		return 0
	}
	return ToFixed(parsed, precision)
}

func ParseQty(qty string) float64 {
	return ParseQtyWithPrecision(qty, 2)
}

func ParseQtyWithPrecision(qty string, precision int) float64 {
	strippedQty := strings.ReplaceAll(strings.ToLower(qty), "ud.", "")
	strippedQty = strings.ReplaceAll(strings.ToLower(strippedQty), "ud", "")
	strippedQty = strings.ReplaceAll(strippedQty, "kg", "")
	return StringToFloat(strippedQty, precision)
}

func ParsePrice(price string) float64 {
	strippedPrice := strings.ReplaceAll(price, "€", "")
	strippedPrice = strings.ReplaceAll(strippedPrice, "/kg", "")
	strippedPrice = strings.ReplaceAll(strippedPrice, ",", ".")
	return StringToFloat(strippedPrice, 2)
}

func ExtractString(val any) string {
	switch v := val.(type) {
	case string:
		return v
	case float64: // Google Sheets returns numbers as float64
		return fmt.Sprintf("%g", v)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", v)
	}
}

func StringToDate(input string) time.Time {
	date, err := time.Parse(constants.TicketDateFormat, input)
	if err != nil {
		slog.Info("Failed to parse date with default format, trying compressed format", "WARN", err)
		date, _ = time.Parse("02/1/2006", input)
	}
	return date
}

// HumanDelay sleeps for 600-1200ms to simulate human-like timing.
// Use this in browser automation to avoid rate-limiting or bot detection.
func HumanDelay() {
	time.Sleep(time.Duration(600+rand.Intn(600)) * time.Millisecond)
}

func GenerateFakeTicketId(date time.Time, total float64) string {
	return date.Format("2006-01-02") + "-" + strconv.FormatFloat(ToFixed(total, 2), 'f', -1, 64)
}

// normalize: uppercase, drop punctuation except "/", collapse whitespace
func Normalize(s string) string {
	s = strings.ToUpper(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '/' {
			return r
		}
		return ' ' // dots, commas, etc. become spaces
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func HashString(s string, length int) string {
	hash := fnv.New64()
	hash.Write([]byte(s))
	hashed := strconv.FormatUint(hash.Sum64(), 16)
	if length > 0 {
		return hashed[:len(hashed)-length]
	}
	return hashed
}
