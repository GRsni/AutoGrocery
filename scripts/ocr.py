# serve_ocr.py - Thin HTTP wrapper around EasyOCR
import easyocr
from flask import Flask, request, jsonify
import base64
import numpy as np
import torch
import threading
from PIL import Image
import io
import os

MAX_SIDE = 1600

app = Flask(__name__)

print("Loading EasyOCR model...")
reader = easyocr.Reader(
    lang_list=['en'],
    # gpu=False,  # No GPU on Pi — CPU-only mode
    model_storage_directory=os.path.expanduser('~/.EasyOCR/model'),
    download_enabled=True
)
gpu_lock = threading.Lock() 
print("EasyOCR loaded successfully!")

def run_ocr(img, canvas):
    with gpu_lock:
        try:
            return reader.readtext(img, canvas_size=canvas)
        finally:
            torch.cuda.empty_cache()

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
        
        image = Image.open(io.BytesIO(base64.b64decode(data['image']))).convert('RGB')
        app.logger.info("OCR request, original size=%s", image.size)
        image.thumbnail((MAX_SIDE, MAX_SIDE))   # in-place, keeps aspect ratio
        arr = np.array(image)

        try:
            results = run_ocr(arr, canvas=1280)
        except torch.cuda.OutOfMemoryError:
            app.logger.warning("OOM, retrying smaller")
            results = run_ocr(arr, canvas=800)
        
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
