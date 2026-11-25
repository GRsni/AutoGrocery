# serve_ocr.py - Thin HTTP wrapper around EasyOCR
import easyocr
from flask import Flask, request, jsonify
import base64
import numpy as np
from PIL import Image
import io
import os

app = Flask(__name__)

print("Loading EasyOCR model...")
reader = easyocr.Reader(
    lang_list=['en'],
    # gpu=False,  # No GPU on Pi — CPU-only mode
    model_storage_directory=os.path.expanduser('~/.EasyOCR/model'),
    download_enabled=True
)
print("EasyOCR loaded successfully!")

@app.route('/health', methods=['GET'])
def health():
    return jsonify({"status": "ok", "service": "easyocr"})

@app.route('/ocr', methods=['POST'])
def ocr():
    """
    Accepts base64-encoded image data and returns detected text.
    
    Request body: {"image": "base64string..."}
    Response:     {"text": "detected text", "confidence": 0.95}
    """
    try:
        data = request.get_json()
        if not data or 'image' not in data:
            return jsonify({"error": "Missing 'image' field"}), 400
        
        # Decode base64 image
        image_bytes = base64.b64decode(data['image'])
        image = Image.open(io.BytesIO(image_bytes)).convert('RGB')
        
        # Run OCR
        results = reader.readtext(np.array(image))
        
        # Extract text and confidence scores
        detected_text = " ".join([r[1] for r in results])
        avg_confidence = sum(r[2] for r in results) / len(results) if results else 0.0
        
        return jsonify({
            "text": detected_text,
            "confidence": round(float(avg_confidence), 4),
            "lines": [
                {
                    "text": r[1],
                    "confidence": round(float(r[2]), 4),
                    "bbox": [[int(x), int(y)] for x, y in r[0]]
                }
                for r in results
            ]
        })
    
    except Exception as e:
        return jsonify({"error": str(e)}), 500

if __name__ == '__main__':
    # Use threading for better concurrency on the Pi
    app.run(host='0.0.0.0', port=8000, threaded=True)
