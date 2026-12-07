package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// AnthropicURL is the address of Anthropic's API (an AI Provider with a blank Base URL)
const AnthropicURL = "https://api.anthropic.com"

// Config of a provider
type Config struct {
	APIKey  string
	BaseURL string // "" the service's own address
	// HTTPClient: nil for the server's own, which connects only to addresses the server may
	// connect to (CheckedHTTPClient); tests give their fake service's client
	HTTPClient *http.Client
	// MaxRetries after a busy or failed answer (the library waits between them); -1 none
	MaxRetries int
	// Timeout of one request (0: 10 minutes)
	Timeout time.Duration
}

type anthropicProvider struct {
	client anthropic.Client
}

// NewAnthropic is Anthropic's Claude. The library's environment defaults (ANTHROPIC_API_KEY,
// ANTHROPIC_BASE_URL, …) are not read: the key and the address are the provider record's.
func NewAnthropic(cfg Config) Provider {
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = CheckedHTTPClient()
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = AnthropicURL
	}
	retries := cfg.MaxRetries
	if retries < 0 {
		retries = 0
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 10 * time.Minute
	}
	client := anthropic.NewClient(
		option.WithoutEnvironmentDefaults(),
		option.WithHTTPClient(httpClient),
		option.WithBaseURL(baseURL+"/"),
		option.WithAPIKey(cfg.APIKey),
		option.WithMaxRetries(retries),
		option.WithRequestTimeout(timeout),
	)
	return &anthropicProvider{client: client}
}

// Turn sends one turn to the Messages API
func (p *anthropicProvider) Turn(ctx context.Context, req Request) (Response, Usage, error) {
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(req.Model),
		MaxTokens: req.MaxTokens,
	}
	if req.Effort != "" {
		params.OutputConfig = anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(req.Effort)}
	}
	for _, block := range req.System {
		text := anthropic.TextBlockParam{Text: block.Text}
		if block.Cache {
			text.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
		params.System = append(params.System, text)
	}
	for _, tool := range req.Tools {
		schema := anthropic.ToolInputSchemaParam{Properties: tool.InputSchema["properties"]}
		required, ok := tool.InputSchema["required"].([]string)
		if ok {
			schema.Required = required
		}
		toolParam := anthropic.ToolParam{Name: tool.Name, Description: anthropic.String(tool.Description), InputSchema: schema}
		params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &toolParam})
	}
	for _, message := range req.Messages {
		var blocks []anthropic.ContentBlockParamUnion
		for _, block := range message.Content {
			converted, err := toAnthropicBlock(block)
			if err != nil {
				return Response{}, Usage{}, err
			}
			blocks = append(blocks, converted)
		}
		if message.Role == RoleAssistant {
			params.Messages = append(params.Messages, anthropic.NewAssistantMessage(blocks...))
		} else {
			params.Messages = append(params.Messages, anthropic.NewUserMessage(blocks...))
		}
	}

	message, err := p.client.Messages.New(ctx, params)
	if err != nil {
		return Response{}, Usage{}, anthropicError(err)
	}
	resp := Response{Model: string(message.Model), StopReason: string(message.StopReason)}
	for _, block := range message.Content {
		switch b := block.AsAny().(type) {
		case anthropic.TextBlock:
			resp.Content = append(resp.Content, Text(b.Text))
		case anthropic.ToolUseBlock:
			resp.Content = append(resp.Content, Block{Type: BlockToolUse, ToolUseID: b.ID, ToolName: b.Name, Input: append(json.RawMessage(nil), b.Input...)})
		case anthropic.ThinkingBlock:
			resp.Content = append(resp.Content, Block{Type: BlockThinking, Text: b.Thinking, Signature: b.Signature})
		case anthropic.RedactedThinkingBlock:
			resp.Content = append(resp.Content, Block{Type: BlockRedactedThinking, Data: []byte(b.Data)})
		}
	}
	usage := Usage{
		InputTokens:      message.Usage.InputTokens,
		OutputTokens:     message.Usage.OutputTokens,
		CacheReadTokens:  message.Usage.CacheReadInputTokens,
		CacheWriteTokens: message.Usage.CacheCreationInputTokens,
	}
	return resp, usage, nil
}

// toAnthropicBlock converts a block of a request
func toAnthropicBlock(block Block) (anthropic.ContentBlockParamUnion, error) {
	var converted anthropic.ContentBlockParamUnion
	switch block.Type {
	case BlockText:
		converted = anthropic.NewTextBlock(block.Text)
		if block.Cache {
			converted.OfText.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
	case BlockDocument:
		converted = anthropic.NewDocumentBlock(anthropic.Base64PDFSourceParam{Data: base64.StdEncoding.EncodeToString(block.Data)})
		if block.Cache {
			converted.OfDocument.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
	case BlockImage:
		converted = anthropic.NewImageBlockBase64(block.MediaType, base64.StdEncoding.EncodeToString(block.Data))
		if block.Cache {
			converted.OfImage.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
	case BlockToolUse:
		input := block.Input
		if len(input) == 0 {
			input = json.RawMessage("{}")
		}
		converted = anthropic.NewToolUseBlock(block.ToolUseID, input, block.ToolName)
	case BlockToolResult:
		converted = anthropic.NewToolResultBlock(block.ToolUseID, block.Text, block.IsError)
		if block.Cache {
			converted.OfToolResult.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
	case BlockThinking:
		converted = anthropic.NewThinkingBlock(block.Signature, block.Text)
	case BlockRedactedThinking:
		converted = anthropic.NewRedactedThinkingBlock(string(block.Data))
	default:
		return converted, errors.New("llm: unknown block type " + block.Type)
	}
	return converted, nil
}

// anthropicError turns the library's error into an *Error (the API key is never in it: the
// library does not put the request's headers into its message, and the message is the
// service's own)
func anthropicError(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		result := &Error{StatusCode: apiErr.StatusCode, Message: apiErr.Message}
		if result.Message == "" {
			result.Message = http.StatusText(apiErr.StatusCode)
		}
		switch apiErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			result.kind = ErrKeyRefused
		case http.StatusTooManyRequests, 529:
			result.kind = ErrBusy
		}
		return result
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &Error{Message: err.Error(), cause: err}
}
