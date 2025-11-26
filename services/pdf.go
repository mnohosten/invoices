package services

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// PDFConfig holds configuration for PDF processing
type PDFConfig struct {
	DPI          int
	ImageFormat  string
	JPEGQuality  int
	MaxFileSize  int64 // in bytes
}

// ensureBinaryPDF checks if a PDF file is base64-encoded and decodes it if necessary
// Returns the path to a binary PDF file, whether it's a temporary file, and any error
func ensureBinaryPDF(pdfPath string) (string, bool, error) {
	// Read the first few bytes to check if it's a binary PDF
	file, err := os.Open(pdfPath)
	if err != nil {
		return "", false, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	header := make([]byte, 5)
	_, err = file.Read(header)
	if err != nil && err != io.EOF {
		return "", false, fmt.Errorf("failed to read file header: %w", err)
	}

	// Check if file starts with PDF magic bytes
	if bytes.HasPrefix(header, []byte("%PDF-")) {
		// Already a binary PDF
		return pdfPath, false, nil
	}

	// File appears to be base64-encoded, decode it
	file.Seek(0, 0)
	content, err := io.ReadAll(file)
	if err != nil {
		return "", false, fmt.Errorf("failed to read file content: %w", err)
	}

	// Decode base64
	decodedContent, err := base64.StdEncoding.DecodeString(string(content))
	if err != nil {
		return "", false, fmt.Errorf("failed to decode base64 content: %w", err)
	}

	// Verify decoded content is a valid PDF
	if !bytes.HasPrefix(decodedContent, []byte("%PDF-")) {
		return "", false, fmt.Errorf("decoded content is not a valid PDF")
	}

	// Create temporary file for the decoded PDF
	tempFile, err := os.CreateTemp("", "decoded-pdf-*.pdf")
	if err != nil {
		return "", false, fmt.Errorf("failed to create temp file: %w", err)
	}

	_, err = tempFile.Write(decodedContent)
	if err != nil {
		tempFile.Close()
		os.Remove(tempFile.Name())
		return "", false, fmt.Errorf("failed to write decoded content: %w", err)
	}

	tempFile.Close()
	return tempFile.Name(), true, nil
}

// ConvertPDFToBase64Images converts PDF pages to base64-encoded images
func ConvertPDFToBase64Images(pdfPath string, config PDFConfig) ([]string, error) {
	// Check if file exists
	if _, err := os.Stat(pdfPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("PDF file not found: %s", pdfPath)
	}

	// Check file size if max is set
	if config.MaxFileSize > 0 {
		fileInfo, err := os.Stat(pdfPath)
		if err != nil {
			return nil, fmt.Errorf("failed to get file info: %w", err)
		}
		if fileInfo.Size() > config.MaxFileSize {
			return nil, fmt.Errorf("file size (%d bytes) exceeds maximum (%d bytes)", fileInfo.Size(), config.MaxFileSize)
		}
	}

	// Check if the PDF file is base64-encoded and decode if necessary
	actualPdfPath, isTemp, err := ensureBinaryPDF(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare PDF: %w", err)
	}
	if isTemp {
		defer os.Remove(actualPdfPath)
	}

	// Create temporary directory for images
	tempDir, err := os.MkdirTemp("", "pdf-images-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer os.RemoveAll(tempDir)

	// Extract images from PDF
	imageFormat := strings.ToLower(config.ImageFormat)
	if imageFormat == "" {
		imageFormat = "jpeg"
	}

	// Try to convert PDF to images using external tools
	// First, try pdftoppm (from poppler-utils)
	err = convertPDFWithPdftoppm(actualPdfPath, tempDir, imageFormat, config.DPI)
	if err != nil {
		// If pdftoppm is not available, try ImageMagick's convert
		err = convertPDFWithImageMagick(actualPdfPath, tempDir, imageFormat, config.DPI, config.JPEGQuality)
		if err != nil {
			return nil, fmt.Errorf("failed to convert PDF to images. Please install pdftoppm (poppler-utils) or ImageMagick: %w", err)
		}
	}

	// Read generated images and convert to base64
	files, err := os.ReadDir(tempDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read temp directory: %w", err)
	}

	var base64Images []string
	for _, file := range files {
		if file.IsDir() {
			continue
		}

		imagePath := filepath.Join(tempDir, file.Name())

		// Read image file
		imageData, err := os.ReadFile(imagePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read image file: %w", err)
		}

		// Convert to base64
		base64Str := base64.StdEncoding.EncodeToString(imageData)

		// Add data URI prefix based on format
		var dataURI string
		if imageFormat == "jpeg" || imageFormat == "jpg" {
			dataURI = "data:image/jpeg;base64," + base64Str
		} else if imageFormat == "png" {
			dataURI = "data:image/png;base64," + base64Str
		} else {
			dataURI = "data:image/jpeg;base64," + base64Str
		}

		base64Images = append(base64Images, dataURI)
	}

	if len(base64Images) == 0 {
		return nil, fmt.Errorf("no images were generated from PDF")
	}

	return base64Images, nil
}

// CalculateFileHash calculates MD5 hash of a file
func CalculateFileHash(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("failed to calculate hash: %w", err)
	}

	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// MovePDF moves a PDF file to a new location
func MovePDF(sourcePath, destPath string) error {
	// Ensure destination directory exists
	destDir := filepath.Dir(destPath)
	if err := EnsureDirectoryExists(destDir); err != nil {
		return err
	}

	// Check if source file exists
	if _, err := os.Stat(sourcePath); os.IsNotExist(err) {
		return fmt.Errorf("source file not found: %s", sourcePath)
	}

	// Check if destination already exists
	if _, err := os.Stat(destPath); err == nil {
		return fmt.Errorf("destination file already exists: %s", destPath)
	}

	// Move the file
	err := os.Rename(sourcePath, destPath)
	if err != nil {
		// If rename fails (e.g., across filesystems), copy and delete
		if err := copyFile(sourcePath, destPath); err != nil {
			return fmt.Errorf("failed to copy file: %w", err)
		}
		if err := os.Remove(sourcePath); err != nil {
			return fmt.Errorf("failed to remove source file: %w", err)
		}
	}

	return nil
}

// EnsureDirectoryExists creates a directory if it doesn't exist
func EnsureDirectoryExists(path string) error {
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	return nil
}

// copyFile copies a file from source to destination
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		return err
	}

	// Sync to flush to disk
	err = destFile.Sync()
	if err != nil {
		return err
	}

	// Copy file permissions
	sourceInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	return os.Chmod(dst, sourceInfo.Mode())
}

// GetPDFPageCount returns the number of pages in a PDF
func GetPDFPageCount(pdfPath string) (int, error) {
	file, err := os.Open(pdfPath)
	if err != nil {
		return 0, fmt.Errorf("failed to open PDF: %w", err)
	}
	defer file.Close()

	conf := model.NewDefaultConfiguration()
	ctx, err := api.ReadContext(file, conf)
	if err != nil {
		return 0, fmt.Errorf("failed to read PDF context: %w", err)
	}

	return ctx.PageCount, nil
}

// ValidatePDF checks if a file is a valid PDF
func ValidatePDF(pdfPath string) error {
	file, err := os.Open(pdfPath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	conf := model.NewDefaultConfiguration()
	_, err = api.ReadContext(file, conf)
	if err != nil {
		return fmt.Errorf("invalid PDF file: %w", err)
	}

	return nil
}

// ConvertImageFormat converts an image from one format to another
func ConvertImageFormat(inputPath, outputPath string, format string, quality int) error {
	// Open source image
	srcFile, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("failed to open source image: %w", err)
	}
	defer srcFile.Close()

	// Decode image
	img, _, err := decodeImage(srcFile)
	if err != nil {
		return fmt.Errorf("failed to decode image: %w", err)
	}

	// Create destination file
	dstFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dstFile.Close()

	// Encode in target format
	switch strings.ToLower(format) {
	case "jpeg", "jpg":
		opts := &jpeg.Options{Quality: quality}
		if err := jpeg.Encode(dstFile, img, opts); err != nil {
			return fmt.Errorf("failed to encode JPEG: %w", err)
		}
	case "png":
		if err := png.Encode(dstFile, img); err != nil {
			return fmt.Errorf("failed to encode PNG: %w", err)
		}
	default:
		return fmt.Errorf("unsupported format: %s", format)
	}

	return nil
}

// decodeImage decodes an image from a reader
func decodeImage(r io.Reader) (image.Image, string, error) {
	// Try JPEG first
	jpegImg, err := jpeg.Decode(r)
	if err == nil {
		return jpegImg, "jpeg", nil
	}

	// Reset reader if possible
	if seeker, ok := r.(io.Seeker); ok {
		seeker.Seek(0, io.SeekStart)
	}

	// Try PNG
	pngImg, err := png.Decode(r)
	if err == nil {
		return pngImg, "png", nil
	}

	return nil, "", fmt.Errorf("unsupported image format")
}

// convertPDFWithPdftoppm converts PDF to images using pdftoppm command
func convertPDFWithPdftoppm(pdfPath, outputDir, format string, dpi int) error {
	// Check if pdftoppm is available
	_, err := os.Stat("/usr/bin/pdftoppm")
	if err != nil {
		// Try common locations
		_, err = os.Stat("/usr/local/bin/pdftoppm")
		if err != nil {
			return fmt.Errorf("pdftoppm not found")
		}
	}

	// Build command
	outputPrefix := filepath.Join(outputDir, "page")

	var formatFlag string
	if format == "png" {
		formatFlag = "-png"
	} else {
		formatFlag = "-jpeg"
	}

	// Execute command
	cmd := exec.Command("pdftoppm", formatFlag, "-r", fmt.Sprintf("%d", dpi), pdfPath, outputPrefix)
	return cmd.Run()
}

// convertPDFWithImageMagick converts PDF to images using ImageMagick's convert command
func convertPDFWithImageMagick(pdfPath, outputDir, format string, dpi, quality int) error {
	// Check if convert is available
	_, err := os.Stat("/usr/bin/convert")
	if err != nil {
		_, err = os.Stat("/usr/local/bin/convert")
		if err != nil {
			return fmt.Errorf("ImageMagick convert not found")
		}
	}

	// Build command
	outputPath := filepath.Join(outputDir, fmt.Sprintf("page-%%03d.%s", format))

	// Execute command
	cmd := exec.Command("convert", "-density", fmt.Sprintf("%d", dpi), "-quality", fmt.Sprintf("%d", quality), pdfPath, outputPath)
	return cmd.Run()
}

// ExtractTextFromPDF extracts text content from a PDF file
func ExtractTextFromPDF(pdfPath string) (string, error) {
	// Check if file exists
	if _, err := os.Stat(pdfPath); os.IsNotExist(err) {
		return "", fmt.Errorf("PDF file not found: %s", pdfPath)
	}

	// Check if the PDF file is base64-encoded and decode if necessary
	actualPdfPath, isTemp, err := ensureBinaryPDF(pdfPath)
	if err != nil {
		return "", fmt.Errorf("failed to prepare PDF: %w", err)
	}
	if isTemp {
		defer os.Remove(actualPdfPath)
	}

	// Try pdftotext first (most reliable)
	text, err := extractTextWithPdftotext(actualPdfPath)
	if err == nil && text != "" {
		return text, nil
	}

	// Fallback to pdfcpu
	text, err = extractTextWithPdfcpu(actualPdfPath)
	if err == nil && text != "" {
		return text, nil
	}

	return "", fmt.Errorf("failed to extract text from PDF: no working extraction method found")
}

// extractTextWithPdftotext extracts text using pdftotext command
func extractTextWithPdftotext(pdfPath string) (string, error) {
	// Check if pdftotext is available
	_, err := exec.LookPath("pdftotext")
	if err != nil {
		return "", fmt.Errorf("pdftotext not found")
	}

	// Create temporary file for output
	tempFile, err := os.CreateTemp("", "pdf-text-*.txt")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	tempPath := tempFile.Name()
	tempFile.Close()
	defer os.Remove(tempPath)

	// Execute pdftotext: pdftotext -layout <input.pdf> <output.txt>
	cmd := exec.Command("pdftotext", "-layout", pdfPath, tempPath)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext execution failed: %w", err)
	}

	// Read extracted text
	textBytes, err := os.ReadFile(tempPath)
	if err != nil {
		return "", fmt.Errorf("failed to read extracted text: %w", err)
	}

	return string(textBytes), nil
}

// extractTextWithPdfcpu extracts text using pdfcpu library
// This is a fallback method and may not work for all PDFs
func extractTextWithPdfcpu(pdfPath string) (string, error) {
	// pdfcpu library doesn't have built-in text extraction
	// This is just a placeholder for potential future implementation
	// For now, we rely on pdftotext as the primary method
	return "", fmt.Errorf("pdfcpu text extraction not implemented - install pdftotext (poppler-utils)")
}
