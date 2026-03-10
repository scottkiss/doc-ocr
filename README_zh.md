# docr

一个简单轻量的命令行工具，支持使用多种 OCR 引擎从文档（PDF）和图像中提取文本。

[English](README.md) | 简体中文

## 功能特性

- **多引擎支持：**
  - `rapid`: RapidOCR (默认) - 轻量且快速的本地识别（无需 API Key）
  - `paddle`: PaddleOCR - 准确的本地识别（无需 API Key）
  - `gemini`: Google Gemini 2.5 Flash - 基于云端的识别（支持直接发送 PDF / 图像，需要 API Key）
- **支持的文件格式：**
  - **PDF:** `.pdf`
  - **图像:** `.jpg`, `.jpeg`, `.png`, `.bmp`, `.tiff`, `.tif`, `.webp`, `.gif`
- **批量处理：** 自动扫描并处理目录下的所有支持文件。
- **自定义提示词 (Prompt)：** 使用 `gemini` 引擎时，支持自定义识别提示词（例如：指示其仅提取表格内容）。

## 前置要求

- **Go 1.21+** (用于从源码编译)
- **Python 3** (本地 OCR 引擎 `rapid` 和 `paddle` 必需)
- 本地引擎所需的 Python 包：
  ```bash
  pip install rapidocr_onnxruntime  # 用于 RapidOCR
  pip install paddleocr             # 用于 PaddleOCR
  ```

## 安装

```bash
cd scripts/docr
go build -o docr main.go
# 你可以将生成的二进制文件移动到 PATH 路径下
mv docr /usr/local/bin/
```

## 配置 (针对云端引擎)

如果你打算使用 `gemini` 引擎，必须配置 API Key。

在 `~/.ocr/config` 创建配置文件：

```bash
mkdir -p ~/.ocr
cat > ~/.ocr/config << EOF
# Google Gemini API Key
gemini_api_key=your_gemini_key
EOF
```

## 使用方法

```bash
用法: docr [选项] <文件/目录转换>

选项:
  -engine, -e string   OCR 引擎: rapid (默认) / gemini / paddle
  -o, -output string   输出文件路径或输出目录 (批量模式)
  -batch               批量处理模式 (输入为目录)
  -prompt string       自定义识别提示词 (仅限 gemini)
  -h, -help            显示帮助信息
```

### 示例

**1. 基础用法 (RapidOCR - 默认)**
```bash
docr document.pdf
docr photo.jpg
```

**2. 指定输出文件**
```bash
docr document.pdf -o result.txt
```

**3. 使用 PaddleOCR (本地)**
```bash
docr -engine paddle document.pdf
```

**4. 使用 Google Gemini (云端)**
```bash
docr -engine gemini document.pdf
```
*(需要在 `~/.ocr/config` 中配置 `gemini_api_key`)*

**5. 自定义提示词 (仅限 Gemini)**
```bash
docr -engine gemini -prompt "仅提取表格，以 Markdown 格式输出" dataset.pdf
```

**6. 批量处理**
自动处理目录下的所有 PDF 和图像，并将结果保存到输出文件夹。
```bash
docr -batch -engine rapid ./docs/ -o ./outputs/
```
