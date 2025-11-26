package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"invoices/db"

	"github.com/sashabaranov/go-openai"
	"gopkg.in/yaml.v3"
)

// Config represents the application configuration
type Config struct {
	OpenAI struct {
		APIKey      string  `yaml:"api_key"`
		Model       string  `yaml:"model"`
		Temperature float32 `yaml:"temperature"`
		MaxTokens   int     `yaml:"max_tokens"`
		Timeout     int     `yaml:"timeout"`
	} `yaml:"openai"`
	PDF struct {
		DPI          int    `yaml:"dpi"`
		MaxFileSize  int    `yaml:"max_file_size"`
		ImageFormat  string `yaml:"image_format"`
		JPEGQuality  int    `yaml:"jpeg_quality"`
	} `yaml:"pdf"`
	Matching struct {
		MinConfidence       float64  `yaml:"min_confidence"`
		AllowPartialMatch   bool     `yaml:"allow_partial_match"`
		PartialMatchFields  []string `yaml:"partial_match_fields"`
	} `yaml:"matching"`
}

// AnalysisResult holds the result of PDF invoice analysis
type AnalysisResult struct {
	IsInvoice        bool
	MatchedContactID *int
	ConfidenceScore  float64
	ExtractedData    map[string]interface{}
	RawResponse      string
	MatchReason      string
}

// LoadConfig reads the configuration from config.yaml
func LoadConfig() (*Config, error) {
	configPath := "./config.yaml"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w (make sure config.yaml exists)", err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Validate required fields
	if config.OpenAI.APIKey == "" || config.OpenAI.APIKey == "your-openai-api-key-here" {
		return nil, fmt.Errorf("OpenAI API key not configured in config.yaml")
	}

	// Set defaults
	if config.OpenAI.Model == "" {
		config.OpenAI.Model = "gpt-4o-mini"
	}
	if config.OpenAI.Temperature == 0 {
		config.OpenAI.Temperature = 0.1
	}
	if config.OpenAI.MaxTokens == 0 {
		config.OpenAI.MaxTokens = 2000
	}
	if config.OpenAI.Timeout == 0 {
		config.OpenAI.Timeout = 60
	}
	if config.PDF.DPI == 0 {
		config.PDF.DPI = 150
	}
	if config.PDF.ImageFormat == "" {
		config.PDF.ImageFormat = "jpeg"
	}
	if config.PDF.JPEGQuality == 0 {
		config.PDF.JPEGQuality = 85
	}
	if config.Matching.MinConfidence == 0 {
		config.Matching.MinConfidence = 0.7
	}

	return &config, nil
}

// AnalyzePDFAsInvoice analyzes a PDF to determine if it's an invoice and which contact it matches
func AnalyzePDFAsInvoice(pdfPath string, contacts []*db.Contact) (*AnalysisResult, error) {
	// Load configuration
	config, err := LoadConfig()
	if err != nil {
		return nil, err
	}

	// Extract text from PDF
	text, err := ExtractTextFromPDF(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract text from PDF: %w", err)
	}

	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("no text content found in PDF")
	}

	// Build the prompt with contact matching rules
	prompt := buildAnalysisPrompt(contacts, config)

	// Call OpenAI API with text
	result, err := callOpenAIText(text, prompt, config)
	if err != nil {
		return nil, err
	}

	return result, nil
}

// buildAnalysisPrompt creates the prompt for OpenAI with contact matching rules
func buildAnalysisPrompt(contacts []*db.Contact, config *Config) string {
	var sb strings.Builder

	sb.WriteString("You are an expert invoice analyzer. Analyze the provided document images and determine:\n\n")
	sb.WriteString("1. Is this document an invoice/bill?\n")
	sb.WriteString("2. If yes, which contact from the list below does it match?\n\n")

	sb.WriteString("## Contacts to Match:\n\n")
	if len(contacts) == 0 {
		sb.WriteString("No contacts defined. Just identify if this is an invoice.\n\n")
	} else {
		for i, contact := range contacts {
			sb.WriteString(fmt.Sprintf("**Contact %d:**\n", i+1))
			sb.WriteString(fmt.Sprintf("- Name: %s\n", contact.Name))
			if contact.CompanyID.Valid {
				sb.WriteString(fmt.Sprintf("- Company ID: %s\n", contact.CompanyID.String))
			}
			if contact.VatID.Valid {
				sb.WriteString(fmt.Sprintf("- VAT ID: %s\n", contact.VatID.String))
			}
			if contact.Address.Valid {
				sb.WriteString(fmt.Sprintf("- Address: %s\n", contact.Address.String))
			}
			if contact.City.Valid {
				sb.WriteString(fmt.Sprintf("- City: %s\n", contact.City.String))
			}
			if contact.PostalCode.Valid {
				sb.WriteString(fmt.Sprintf("- Postal Code: %s\n", contact.PostalCode.String))
			}
			if contact.Country.Valid {
				sb.WriteString(fmt.Sprintf("- Country: %s\n", contact.Country.String))
			}
			sb.WriteString("\n")
		}
	}

	sb.WriteString("## Matching Rules:\n\n")
	sb.WriteString("- An invoice matches a contact if the recipient/customer information on the invoice matches the contact details\n")
	if config.Matching.AllowPartialMatch {
		sb.WriteString("- Partial matches are ALLOWED: If the name matches and at least ONE of the following fields matches (")
		sb.WriteString(strings.Join(config.Matching.PartialMatchFields, ", "))
		sb.WriteString("), consider it a match\n")
	} else {
		sb.WriteString("- Exact matches required: All provided contact fields must match\n")
	}
	sb.WriteString(fmt.Sprintf("- Minimum confidence threshold: %.0f%%\n\n", config.Matching.MinConfidence*100))

	sb.WriteString("## Response Format:\n\n")
	sb.WriteString("Respond ONLY with a valid JSON object (no markdown code blocks):\n\n")
	sb.WriteString("```json\n")
	sb.WriteString("{\n")
	sb.WriteString("  \"is_invoice\": true or false,\n")
	sb.WriteString("  \"matched_contact_id\": null or contact number (1, 2, etc.),\n")
	sb.WriteString("  \"confidence_score\": 0.0 to 1.0,\n")
	sb.WriteString("  \"match_reason\": \"Explanation of why it matched or didn't match\",\n")
	sb.WriteString("  \"extracted_data\": {\n")
	sb.WriteString("    \"invoice_number\": \"extracted invoice number\",\n")
	sb.WriteString("    \"date\": \"extracted date\",\n")
	sb.WriteString("    \"total_amount\": \"extracted amount\",\n")
	sb.WriteString("    \"customer_name\": \"extracted customer name\",\n")
	sb.WriteString("    \"customer_company_id\": \"extracted company ID\",\n")
	sb.WriteString("    \"customer_vat_id\": \"extracted VAT ID\"\n")
	sb.WriteString("  }\n")
	sb.WriteString("}\n")
	sb.WriteString("```\n")

	return sb.String()
}

// callOpenAIText calls OpenAI API with extracted text and prompt
func callOpenAIText(pdfText string, systemPrompt string, config *Config) (*AnalysisResult, error) {
	client := openai.NewClient(config.OpenAI.APIKey)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(config.OpenAI.Timeout)*time.Second)
	defer cancel()

	// Build user message with the PDF text
	userMessage := fmt.Sprintf("Here is the text content extracted from the PDF document:\n\n%s", pdfText)

	// Create chat completion request
	req := openai.ChatCompletionRequest{
		Model:       config.OpenAI.Model,
		Temperature: config.OpenAI.Temperature,
		MaxTokens:   config.OpenAI.MaxTokens,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: systemPrompt,
			},
			{
				Role:    openai.ChatMessageRoleUser,
				Content: userMessage,
			},
		},
	}

	// Call API
	resp, err := client.CreateChatCompletion(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("OpenAI API call failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("no response from OpenAI")
	}

	responseText := resp.Choices[0].Message.Content

	// Parse JSON response
	result, err := parseAnalysisResponse(responseText)
	if err != nil {
		return nil, fmt.Errorf("failed to parse OpenAI response: %w\nRaw response: %s", err, responseText)
	}

	result.RawResponse = responseText

	return result, nil
}

// callOpenAIVision calls OpenAI Vision API with the images and prompt
func callOpenAIVision(images []string, prompt string, config *Config) (*AnalysisResult, error) {
	client := openai.NewClient(config.OpenAI.APIKey)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(config.OpenAI.Timeout)*time.Second)
	defer cancel()

	// Build message content with images
	var messageParts []openai.ChatMessagePart

	// Add text prompt
	messageParts = append(messageParts, openai.ChatMessagePart{
		Type: openai.ChatMessagePartTypeText,
		Text: prompt,
	})

	// Add images
	for _, imageDataURI := range images {
		messageParts = append(messageParts, openai.ChatMessagePart{
			Type: openai.ChatMessagePartTypeImageURL,
			ImageURL: &openai.ChatMessageImageURL{
				URL: imageDataURI,
			},
		})
	}

	// Create chat completion request
	req := openai.ChatCompletionRequest{
		Model:       config.OpenAI.Model,
		Temperature: config.OpenAI.Temperature,
		MaxTokens:   config.OpenAI.MaxTokens,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:         openai.ChatMessageRoleUser,
				MultiContent: messageParts,
			},
		},
	}

	// Call API
	resp, err := client.CreateChatCompletion(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("OpenAI API call failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("no response from OpenAI")
	}

	responseText := resp.Choices[0].Message.Content

	// Parse JSON response
	result, err := parseAnalysisResponse(responseText)
	if err != nil {
		return nil, fmt.Errorf("failed to parse OpenAI response: %w\nRaw response: %s", err, responseText)
	}

	result.RawResponse = responseText

	return result, nil
}

// parseAnalysisResponse parses the JSON response from OpenAI
func parseAnalysisResponse(responseText string) (*AnalysisResult, error) {
	// Remove markdown code blocks if present
	responseText = strings.TrimSpace(responseText)
	responseText = strings.TrimPrefix(responseText, "```json")
	responseText = strings.TrimPrefix(responseText, "```")
	responseText = strings.TrimSuffix(responseText, "```")
	responseText = strings.TrimSpace(responseText)

	var parsed struct {
		IsInvoice         bool                   `json:"is_invoice"`
		MatchedContactID  *int                   `json:"matched_contact_id"`
		ConfidenceScore   float64                `json:"confidence_score"`
		MatchReason       string                 `json:"match_reason"`
		ExtractedData     map[string]interface{} `json:"extracted_data"`
	}

	if err := json.Unmarshal([]byte(responseText), &parsed); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	result := &AnalysisResult{
		IsInvoice:        parsed.IsInvoice,
		MatchedContactID: parsed.MatchedContactID,
		ConfidenceScore:  parsed.ConfidenceScore,
		ExtractedData:    parsed.ExtractedData,
		MatchReason:      parsed.MatchReason,
	}

	return result, nil
}
