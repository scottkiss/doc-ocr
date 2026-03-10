// 📄 Document / Image OCR Tool (docr)
// Supported engines:
//   - gemini : Google Gemini 2.5 Flash (Directly send PDF / Image)
//   - paddle : PaddleOCR local recognition (No API Key needed)
//   - rapid  : RapidOCR local recognition (Lightweight, fast, no API Key needed)
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gen2brain/go-fitz"
)

// ── Constants ────────────────────────────────────────────────────────────────

const (
	geminiModel = "gemini-2.5-flash"

	defaultPrompt = `Please identify all the text content in this document.
Requirements:
1. Extract all visible text completely, maintaining the original paragraph structure.
2. Keep the row and column alignment format of tables (represented by Markdown tables).
3. If there are titles or page numbers, please mark them clearly.
4. For blurred or uncertain text, mark with [?].
5. Output the recognized content directly, do not add extra explanations.`
)

// ── File Type Checks ─────────────────────────────────────────────────────────

// Supported image extensions
var imageExts = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".bmp":  "image/bmp",
	".tiff": "image/tiff",
	".tif":  "image/tiff",
	".webp": "image/webp",
	".gif":  "image/gif",
}

func isImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	_, ok := imageExts[ext]
	return ok
}

func isPDFFile(path string) bool {
	return strings.ToLower(filepath.Ext(path)) == ".pdf"
}

func isSupportedFile(path string) bool {
	return isPDFFile(path) || isImageFile(path)
}

func imageMimeType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if mime, ok := imageExts[ext]; ok {
		return mime
	}
	return "application/octet-stream"
}

// ── Configuration ────────────────────────────────────────────────────────────

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ocr", "config")
}

func loadConfig() map[string]string {
	path := configPath()
	data, err := os.ReadFile(path)
	cfg := make(map[string]string)
	if err != nil {
		return cfg
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok {
			cfg[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return cfg
}

func mustKey(cfg map[string]string, key string) string {
	v := cfg[key]
	if v == "" {
		fmt.Printf("❌ %s not found in config file\n\n", key)
		path := configPath()
		fmt.Println("Please create config file:")
		fmt.Printf("  mkdir -p %s\n", filepath.Dir(path))
		fmt.Printf("  cat > %s << EOF\n", path)
		fmt.Println("  # Google Gemini API Key")
		fmt.Println("  gemini_api_key=your_gemini_key")
		fmt.Println("  # SiliconFlow API Key（用于 DeepSeek-OCR）")
		fmt.Println("  siliconflow_api_key=your_siliconflow_key")
		fmt.Println("  EOF")
		os.Exit(1)
	}
	return v
}

// ── Gemini Engine ────────────────────────────────────────────────────────────

// geminiRequest / geminiResponse are the data structures required calling Gemini REST API

type geminiRequest struct {
	Contents []geminiContent `json:"contents"`
}
type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}
type geminiPart struct {
	Text       string        `json:"text,omitempty"`
	InlineData *geminiInline `json:"inline_data,omitempty"`
}
type geminiInline struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}
type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// callGemini generic Gemini API call, passing MIME type and base64 data
func callGemini(mimeType, dataB64, prompt, apiKey string) (string, error) {
	fmt.Printf("🤖 Engine: Gemini  Model: %s\n", geminiModel)

	body := geminiRequest{
		Contents: []geminiContent{{
			Parts: []geminiPart{
				{InlineData: &geminiInline{MimeType: mimeType, Data: dataB64}},
				{Text: prompt},
			},
		}},
	}
	payload, _ := json.Marshal(body)

	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		geminiModel, apiKey,
	)

	client := &http.Client{Timeout: 300 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("Request Gemini API failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Gemini API returned %d: %s", resp.StatusCode, string(respBody))
	}

	var result geminiResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("Parse response failed: %w", err)
	}
	if result.Error != nil {
		return "", fmt.Errorf("Gemini API error: %s", result.Error.Message)
	}
	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("Gemini returned empty result")
	}

	var texts []string
	for _, p := range result.Candidates[0].Content.Parts {
		if p.Text != "" {
			texts = append(texts, p.Text)
		}
	}
	return strings.Join(texts, "\n"), nil
}

func ocrWithGemini(filePath, prompt, apiKey string) (string, error) {
	fmt.Printf("📄 Reading: %s\n", filePath)
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("Read file failed: %w", err)
	}
	dataB64 := base64.StdEncoding.EncodeToString(raw)

	mimeType := "application/pdf"
	if isImageFile(filePath) {
		mimeType = imageMimeType(filePath)
	}

	return callGemini(mimeType, dataB64, prompt, apiKey)
}

// ── PaddleOCR Engine (Local) ─────────────────────────────────────────────────

// pdfToTempImages renders each PDF page to a temporary PNG file, and returns the list of file paths
func pdfToTempImages(pdfPath string) ([]string, string, error) {
	doc, err := fitz.New(pdfPath)
	if err != nil {
		return nil, "", fmt.Errorf("Open PDF failed: %w", err)
	}
	defer doc.Close()

	tmpDir, err := os.MkdirTemp("", "docr-*")
	if err != nil {
		return nil, "", fmt.Errorf("Create temp directory failed: %w", err)
	}

	var paths []string
	for i := 0; i < doc.NumPage(); i++ {
		img, err := doc.ImageDPI(i, 200)
		if err != nil {
			return nil, tmpDir, fmt.Errorf("Render page %d failed: %w", i+1, err)
		}
		path := filepath.Join(tmpDir, fmt.Sprintf("page_%04d.png", i+1))
		f, err := os.Create(path)
		if err != nil {
			return nil, tmpDir, err
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			return nil, tmpDir, err
		}
		f.Close()
		paths = append(paths, path)
	}
	return paths, tmpDir, nil
}

// Inline Python script for PaddleOCR, takes image path and outputs plain text
const paddleScript = `
import sys
from paddleocr import PaddleOCR
try:
    ocr = PaddleOCR(lang='ch')
except Exception:
    ocr = PaddleOCR(use_angle_cls=True, lang='ch', show_log=False)
for img_path in sys.argv[1:]:
    result = ocr.ocr(img_path)
    if not result:
        continue
    for r in result:
        # PaddleOCR v5+: OCRResult dict-like with 'rec_texts'
        if hasattr(r, 'get') and r.get('rec_texts'):
            for t in r['rec_texts']:
                print(t)
        # PaddleOCR v4 and earlier: list of [box, (text, score)]
        elif isinstance(r, list):
            for line in r:
                if line and len(line) >= 2:
                    t = line[1]
                    print(t[0] if isinstance(t, (list, tuple)) else t)
`

// runPaddleOnImages executes PaddleOCR on a group of image paths and returns the merged result
func runPaddleOnImages(imgPaths []string) (string, error) {
	var results []string
	for i, imgPath := range imgPaths {
		if len(imgPaths) > 1 {
			fmt.Printf("   Recognizing page %d/%d...", i+1, len(imgPaths))
		} else {
			fmt.Print("   Recognizing...")
		}

		cmd := exec.Command("python3", "-c", paddleScript, imgPath)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("PaddleOCR execution failed (Item %d): %s\n%s", i+1, err, stderr.String())
		}

		text := strings.TrimSpace(stdout.String())
		if len(imgPaths) > 1 {
			results = append(results, fmt.Sprintf("<!-- Page %d -->\n%s", i+1, text))
		} else {
			results = append(results, text)
		}
		fmt.Println(" ✓")
	}

	return strings.Join(results, "\n\n"), nil
}

func ocrWithPaddle(filePath string) (string, error) {
	fmt.Println("🤖 Engine: PaddleOCR (Local)")

	if isImageFile(filePath) {
		// 图片文件：直接传给 PaddleOCR
		fmt.Printf("📄 Reading: %s\n", filePath)
		return runPaddleOnImages([]string{filePath})
	}

	// PDF 文件：先转为临时图片
	fmt.Printf("📄 Reading and converting pages: %s\n", filePath)
	pages, tmpDir, err := pdfToTempImages(filePath)
	if tmpDir != "" {
		defer os.RemoveAll(tmpDir)
	}
	if err != nil {
		return "", err
	}
	fmt.Printf("   Total %d pages\n", len(pages))

	return runPaddleOnImages(pages)
}

// ── RapidOCR Engine (Local) ──────────────────────────────────────────────────

const rapidScript = `
import sys
from rapidocr_onnxruntime import RapidOCR
ocr = RapidOCR()
for img_path in sys.argv[1:]:
    result, _ = ocr(img_path)
    if result:
        for line in result:
            print(line[1])
`

// runRapidOnImages executes RapidOCR on a group of image paths and returns the merged result
func runRapidOnImages(imgPaths []string) (string, error) {
	var results []string
	for i, imgPath := range imgPaths {
		if len(imgPaths) > 1 {
			fmt.Printf("   Recognizing page %d/%d...", i+1, len(imgPaths))
		} else {
			fmt.Print("   Recognizing...")
		}

		cmd := exec.Command("python3", "-c", rapidScript, imgPath)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("RapidOCR execution failed (Item %d): %s\n%s", i+1, err, stderr.String())
		}

		text := strings.TrimSpace(stdout.String())
		if len(imgPaths) > 1 {
			results = append(results, fmt.Sprintf("<!-- Page %d -->\n%s", i+1, text))
		} else {
			results = append(results, text)
		}
		fmt.Println(" ✓")
	}

	return strings.Join(results, "\n\n"), nil
}

func ocrWithRapid(filePath string) (string, error) {
	fmt.Println("🤖 Engine: RapidOCR (Local)")

	if isImageFile(filePath) {
		// 图片文件：直接传给 RapidOCR
		fmt.Printf("📄 Reading: %s\n", filePath)
		return runRapidOnImages([]string{filePath})
	}

	// PDF 文件：先转为临时图片
	fmt.Printf("📄 Reading and converting pages: %s\n", filePath)
	pages, tmpDir, err := pdfToTempImages(filePath)
	if tmpDir != "" {
		defer os.RemoveAll(tmpDir)
	}
	if err != nil {
		return "", err
	}
	fmt.Printf("   Total %d pages\n", len(pages))

	return runRapidOnImages(pages)
}

// ── Main Entry ───────────────────────────────────────────────────────────────

func ocrFile(filePath, engine, prompt string, cfg map[string]string) (string, error) {
	switch engine {
	case "gemini":
		return ocrWithGemini(filePath, prompt, mustKey(cfg, "gemini_api_key"))
	case "paddle":
		return ocrWithPaddle(filePath)
	case "rapid":
		return ocrWithRapid(filePath)
	default:
		fmt.Printf("❌ Unknown engine: %s, optional values: gemini / paddle / rapid\n", engine)
		os.Exit(1)
		return "", nil
	}
}

func saveResult(text, outPath string) {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Printf("❌ Create directory failed: %s\n", err)
		return
	}
	if err := os.WriteFile(outPath, []byte(text), 0o644); err != nil {
		fmt.Printf("❌ Write file failed: %s\n", err)
		return
	}
	fmt.Printf("✅ Result saved: %s\n", outPath)
}

func processSingle(filePath, engine, prompt, output string, cfg map[string]string) {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		fmt.Printf("❌ File not found: %s\n", filePath)
		os.Exit(1)
	}

	if !isSupportedFile(filePath) {
		fmt.Printf("❌ Unsupported file type: %s\n", filepath.Ext(filePath))
		fmt.Println("   Supported formats: .pdf .jpg .jpeg .png .bmp .tiff .tif .webp .gif")
		os.Exit(1)
	}

	result, err := ocrFile(filePath, engine, prompt, cfg)
	if err != nil {
		fmt.Printf("❌ OCR failed: %s\n", err)
		os.Exit(1)
	}

	sep := strings.Repeat("=", 60)
	fmt.Printf("\n%s\n📝 Recognition Result:\n%s\n%s\n%s\n", sep, sep, result, sep)

	if output == "" {
		ext := filepath.Ext(filePath)
		output = filePath[:len(filePath)-len(ext)] + ".txt"
	}
	saveResult(result, output)
}

func processBatch(inputDir, engine, prompt, outputDir string, cfg map[string]string) {
	// 收集 PDF 和图片文件
	var entries []string
	supportedPatterns := []string{"*.pdf", "*.jpg", "*.jpeg", "*.png", "*.bmp", "*.tiff", "*.tif", "*.webp", "*.gif"}
	for _, pattern := range supportedPatterns {
		matches, _ := filepath.Glob(filepath.Join(inputDir, pattern))
		entries = append(entries, matches...)
		// 同时匹配大写扩展名
		upper := strings.ToUpper(pattern)
		if upper != pattern {
			matches, _ = filepath.Glob(filepath.Join(inputDir, upper))
			entries = append(entries, matches...)
		}
	}

	if len(entries) == 0 {
		fmt.Printf("⚠️  No supported files in directory: %s\n", inputDir)
		fmt.Println("   Supported formats: .pdf .jpg .jpeg .png .bmp .tiff .tif .webp .gif")
		return
	}

	if outputDir == "" {
		outputDir = filepath.Join(inputDir, "ocr_output")
	}
	os.MkdirAll(outputDir, 0o755)

	fmt.Printf("🗂️  Found %d files, Engine: %s\n", len(entries), engine)
	for i, file := range entries {
		name := filepath.Base(file)
		fmt.Printf("\n[%d/%d] Processing: %s\n", i+1, len(entries), name)

		result, err := ocrFile(file, engine, prompt, cfg)
		if err != nil {
			fmt.Printf("❌ Processing failed: %s\n", err)
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		outFile := filepath.Join(outputDir, stem+".txt")
		saveResult(result, outFile)
	}
	fmt.Printf("\n🎉 Batch processing completed, results saved in: %s\n", outputDir)
}

// ── CLI ──────────────────────────────────────────────────────────────────────

func printUsage() {
	fmt.Fprintf(os.Stderr, `Document / Image OCR Tool (docr) - Supports Gemini / PaddleOCR / RapidOCR

Usage: docr [Options] <File/Dir>

Supported formats:
  PDF:   .pdf
  Image: .jpg .jpeg .png .bmp .tiff .tif .webp .gif

Config file: ~/.ocr/config
  gemini_api_key=your_gemini_key

Examples:
  # Use RapidOCR local recognition (default)
  docr document.pdf
  docr photo.jpg

  # Use Gemini recognition
  docr -engine gemini document.pdf

  # Use PaddleOCR local recognition
  docr -engine paddle document.pdf

  # Specify output file
  docr document.pdf -o result.txt

  # Batch process directory (auto detect PDF and images)
  docr -batch -engine rapid ./docs/ -o ./outputs/

  # Custom prompt (only for gemini engine)
  docr -prompt "Extract tables only, output in Markdown" document.pdf

Options:
  -engine, -e string   OCR Engine: rapid (default) / gemini / paddle
  -o, -output string   Output file path or Output directory (Batch mode)
  -batch               Batch processing mode (input is directory)
  -prompt string       Custom recognition prompt (only for gemini)
  -h, -help            Display help information
`)
}

func main() {
	engine := "rapid"
	output := ""
	prompt := defaultPrompt
	batch := false
	var positional []string

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help" || a == "-help":
			printUsage()
			os.Exit(0)
		case a == "-batch" || a == "--batch":
			batch = true
		case a == "-engine" || a == "--engine" || a == "-e":
			i++
			if i >= len(args) {
				fmt.Fprintln(os.Stderr, "❌ -engine requires an argument")
				os.Exit(1)
			}
			engine = args[i]
		case a == "-o" || a == "-output" || a == "--output":
			i++
			if i >= len(args) {
				fmt.Fprintln(os.Stderr, "❌ -o requires an argument")
				os.Exit(1)
			}
			output = args[i]
		case a == "-prompt" || a == "--prompt":
			i++
			if i >= len(args) {
				fmt.Fprintln(os.Stderr, "❌ -prompt requires an argument")
				os.Exit(1)
			}
			prompt = args[i]
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "❌ Unknown option: %s\n", a)
			printUsage()
			os.Exit(1)
		default:
			positional = append(positional, a)
		}
	}

	if len(positional) < 1 {
		printUsage()
		os.Exit(1)
	}
	input := positional[0]

	if engine != "gemini" && engine != "paddle" && engine != "rapid" {
		fmt.Printf("❌ Unknown engine: %s, optional values: gemini / paddle / rapid\n", engine)
		os.Exit(1)
	}

	cfg := loadConfig()

	if batch {
		processBatch(input, engine, prompt, output, cfg)
	} else {
		processSingle(input, engine, prompt, output, cfg)
	}
}
