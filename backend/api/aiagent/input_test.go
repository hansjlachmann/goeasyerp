package aiagent

import (
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
)

// A pasted text is the Try's e-mail: attach_source "email" finds it as a text file
func TestTryTextIsTheEmail(t *testing.T) {
	input, err := tryInput(tables.AIAgentTryInput{Text: "Please send 5 of item 1000", From: "buyer@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	run := &runState{input: input}
	name, data, ok := run.sourceFile("email")
	if !ok || name != "Try.txt" || string(data) != "Please send 5 of item 1000" {
		t.Fatalf("the pasted text is not the e-mail: %q %q %v", name, data, ok)
	}
}
