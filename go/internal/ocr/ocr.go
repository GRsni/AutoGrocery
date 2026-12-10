package ocr

import (
	"autoGrocery/pkg/constants"
	"autoGrocery/utils"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

type OCRLine struct {
	Text        string  `json:"text"`
	Confidence  float64 `json:"confidence"`
	BoundingBox [][]int `json:"bbox"`
}

type OCRResponse struct {
	Text       string    `json:"text"`
	Confidence float64   `json:"confidence"`
	Error      string    `json:"error,omitempty"`
	Lines      []OCRLine `json:"lines"`
}

func LoadOCRClient() (*http.Client, error) {
	// CPU-only OCR on a Pi can be slow, so use a generous timeout
	client := &http.Client{Timeout: constants.OCRTimeoutSeconds * time.Second}

	err := checkHealth(client, constants.OCRUrl)
	if err != nil {
		return nil, fmt.Errorf("ocr service was not healthy: %v", err)
	}
	return client, nil
}

func ReadText(client *http.Client, imageData []byte) (*OCRResponse, error) {

	body, err := json.Marshal(map[string]string{
		"image": base64.StdEncoding.EncodeToString(imageData),
	})
	if err != nil {
		return nil, fmt.Errorf("unable to marshal imagedata: %v", err)
	}

	rawResponse, err := callOCRService(client, constants.OCRUrl, body)
	if err != nil {
		return nil, fmt.Errorf("unable to find text in image: %v", err)
	}

	return condenseText(*rawResponse), nil

}

func checkHealth(client *http.Client, url string) error {
	check, err := client.Get(url + "/health")
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(check.Body)
	if err != nil {
		return err
	}
	defer check.Body.Close()

	var health map[string]string
	if err := json.Unmarshal(raw, &health); err != nil {
		return err
	}
	if health["status"] != "ok" {
		return fmt.Errorf("ocr service not healthy")
	}
	return nil
}

func callOCRService(client *http.Client, url string, body []byte) (*OCRResponse, error) {

	resp, err := client.Post(url+"/ocr", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var out OCRResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ocr service returned %d: %s", resp.StatusCode, out.Error)
	}
	return &out, nil
}

func condenseText(raw OCRResponse) *OCRResponse {

	var condensed OCRResponse
	condensed.Text = raw.Text
	condensed.Error = raw.Error
	condensed.Confidence = raw.Confidence
	condensed.Lines = make([]OCRLine, 0)

	for i := 0; i < len(raw.Lines); i++ {
		textsToCombine := make([]string, 0)
		confidences := make([]float64, 0)
		line := raw.Lines[i]
		textsToCombine = append(textsToCombine, line.Text)
		confidences = append(confidences, line.Confidence)
		newBB := line.BoundingBox

		for nextRow := i + 1; nextRow < len(raw.Lines); nextRow++ {
			nextLine := raw.Lines[nextRow]
			// Bounding boxes must be well-formed to compare Y coordinates;
			// malformed boxes stop condensing rather than panicking.
			if len(newBB) < 2 || len(newBB[1]) < 2 ||
				len(nextLine.BoundingBox) == 0 || len(nextLine.BoundingBox[0]) < 2 {
				break
			}
			nextUpperLeft := nextLine.BoundingBox[0]
			// compare Y coord for top left corner of both bounding boxes
			if math.Abs(float64(nextUpperLeft[1]-newBB[1][1])) < constants.OCRSameLineVerticalThresholdPixels {
				textsToCombine = append(textsToCombine, nextLine.Text)
				confidences = append(confidences, nextLine.Confidence)
				// Only update bounding box corners if they exist (4-corner format)
				if len(nextLine.BoundingBox) >= 3 && len(newBB) >= 3 {
					newBB[1] = nextLine.BoundingBox[1]
					newBB[2] = nextLine.BoundingBox[2]
				}
				i = nextRow
				continue
			}
			break
		}
		combinedText := strings.Join(textsToCombine, " ")
		normalized := utils.Normalize(combinedText)
		averageConfidence := utils.Average(confidences)

		condensed.Lines = append(condensed.Lines, OCRLine{Text: normalized, Confidence: averageConfidence, BoundingBox: newBB})
	}

	return &condensed
}
