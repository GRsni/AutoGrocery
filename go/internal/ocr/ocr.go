package ocr

import "github.com/otiai10/gosseract/v2"

func ReadText() []string {
	client := gosseract.NewClient()
	defer client.Close()

	return make([]string, 0)
}
