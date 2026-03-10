# docr

English | [简体中文](README_zh.md)

A simple and lightweight CLI tool for extracting text from documents (PDFs) and images using various OCR engines.

## Features

- **Multi-Engine Support:**
  - `rapid`: RapidOCR (default) - Lightweight and fast local recognition (No API Key needed)
  - `paddle`: PaddleOCR - Accurate local recognition (No API Key needed)
  - `gemini`: Google Gemini 2.5 Flash - Cloud-based recognition (Directly sends PDF / Image, API Key required)
- **Supported File Formats:**
  - **PDF:** `.pdf`
  - **Images:** `.jpg`, `.jpeg`, `.png`, `.bmp`, `.tiff`, `.tif`, `.webp`, `.gif`
- **Batch Processing:** Automatically scans and processes all supported files within a directory.
- **Custom Prompts:** Allows customizing the recognition prompt when using the `gemini` engine (e.g., instructing it to extract only tables).

## Prerequisites

- **Go 1.21+** (for building from source)
- **Python 3** (required for `rapid` and `paddle` local OCR engines)
- Python packages for local engines:
  ```bash
  pip install rapidocr_onnxruntime  # For RapidOCR
  pip install paddleocr             # For PaddleOCR
  ```

## Installation

```bash
cd scripts/docr
go build -o docr main.go
# You can move the binary to your PATH
mv docr /usr/local/bin/
```

## Configuration (For Cloud Engines)

If you intend to use the `gemini` engine, you must configure your API key.

Create a configuration file at `~/.ocr/config`:

```bash
mkdir -p ~/.ocr
cat > ~/.ocr/config << EOF
# Google Gemini API Key
gemini_api_key=your_gemini_key
EOF
```

## Usage

```bash
Usage: docr [Options] <File/Dir>

Options:
  -engine, -e string   OCR Engine: rapid (default) / gemini / paddle
  -o, -output string   Output file path or Output directory (Batch mode)
  -batch               Batch processing mode (input is directory)
  -prompt string       Custom recognition prompt (only for gemini)
  -h, -help            Display help information
```

### Examples

**1. Basic Usage (RapidOCR - Default)**
```bash
docr document.pdf
docr photo.jpg
```

**2. Specify Output File**
```bash
docr document.pdf -o result.txt
```

**3. Use PaddleOCR (Local)**
```bash
docr -engine paddle document.pdf
```

**4. Use Google Gemini (Cloud)**
```bash
docr -engine gemini document.pdf
```
*(Requires `gemini_api_key` in `~/.ocr/config`)*

**5. Custom Prompt (Gemini Only)**
```bash
docr -engine gemini -prompt "Extract tables only, output in Markdown" dataset.pdf
```

**6. Batch Processing**
Automatically process all PDFs and Images in a directory and save results to an output folder.
```bash
docr -batch -engine rapid ./docs/ -o ./outputs/
```
