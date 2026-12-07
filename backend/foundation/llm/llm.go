// Package llm talks to the AI services the AI agents use. A Provider takes one turn of a
// conversation — the system prompt, the tools, the messages so far — and gives the model's
// answer and what it used. The types here belong to no service, so another service can be added
// next to Anthropic's (the only one in version 1).
//
// The service's API key comes from the AI Provider record, never from the environment, and is
// never written into a log or an error message.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Role of a message
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Kinds of content block
const (
	BlockText             = "text"
	BlockDocument         = "document"          // a PDF: Data, MediaType application/pdf
	BlockImage            = "image"             // Data, MediaType image/png, image/jpeg, image/gif, image/webp
	BlockToolUse          = "tool_use"          // the model calls a tool: ToolUseID, ToolName, Input
	BlockToolResult       = "tool_result"       // the tool's answer: ToolUseID, Text, IsError
	BlockThinking         = "thinking"          // the model's reasoning: Text, Signature (sent back as it came)
	BlockRedactedThinking = "redacted_thinking" // reasoning the service keeps hidden: Data (sent back as it came)
)

// Block is one piece of a message
type Block struct {
	Type      string
	Text      string
	Data      []byte // documents and images: the file; redacted thinking: the service's data
	MediaType string
	ToolUseID string
	ToolName  string
	Input     json.RawMessage // a tool call's arguments (JSON object)
	IsError   bool
	Signature string
	// Cache marks the end of the part of the request the service may keep for the next requests
	// (prompt caching); on system blocks and the last block of a message
	Cache bool
}

// Text is a text block
func Text(text string) Block { return Block{Type: BlockText, Text: text} }

// Message is one turn of the conversation
type Message struct {
	Role    string
	Content []Block
}

// Tool the model may call
type Tool struct {
	Name        string
	Description string
	// InputSchema is the JSON schema of the arguments (an object: its properties and required)
	InputSchema map[string]any
}

// Request is one turn
type Request struct {
	Model     string
	Effort    string // low, medium, high, xhigh, max ("" the model's own)
	MaxTokens int64
	System    []Block // text blocks; the last one usually Cache
	Tools     []Tool
	Messages  []Message
}

// Stop reasons
const (
	StopEndTurn   = "end_turn"
	StopToolUse   = "tool_use"
	StopMaxTokens = "max_tokens"
	StopRefusal   = "refusal"
)

// Response is the model's answer
type Response struct {
	Model      string // the model that answered
	Content    []Block
	StopReason string
}

// Usage of one turn, in tokens
type Usage struct {
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
}

// Add adds another turn's usage
func (u *Usage) Add(other Usage) {
	u.InputTokens += other.InputTokens
	u.OutputTokens += other.OutputTokens
	u.CacheReadTokens += other.CacheReadTokens
	u.CacheWriteTokens += other.CacheWriteTokens
}

// Provider is an AI service
type Provider interface {
	Turn(ctx context.Context, req Request) (Response, Usage, error)
}

// What went wrong talking to the service (errors.Is): the rest is an *Error with the service's
// status and message
var (
	// ErrKeyRefused: the service did not accept the API key (401, 403)
	ErrKeyRefused = errors.New("the AI service refused the API key")
	// ErrBusy: the service is overloaded or the rate limit is reached (429, 529), also after the
	// retries
	ErrBusy = errors.New("the AI service is busy")
)

// Error is an answer of the service that is not a success
type Error struct {
	StatusCode int    // 0: no answer (the connection failed)
	Message    string // the service's message, without the API key
	kind       error
	cause      error // no answer: why (errors.As finds an *AddressRefusedError in it)
}

func (e *Error) Error() string {
	if e.StatusCode == 0 {
		return "the AI service could not be reached: " + e.Message
	}
	return fmt.Sprintf("the AI service answered %d: %s", e.StatusCode, e.Message)
}

// Is: ErrKeyRefused, ErrBusy
func (e *Error) Is(target error) bool { return e.kind != nil && target == e.kind }

// Unwrap: why there was no answer
func (e *Error) Unwrap() error { return e.cause }
