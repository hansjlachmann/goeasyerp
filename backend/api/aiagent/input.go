package aiagent

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/blobfile"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/mail"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// EmailInput: an e-mail in its raw form (.eml) as the agent's input
func EmailInput(raw []byte, name string) (Input, error) {
	parsed, err := mail.ParseMessage(raw)
	if err != nil {
		return Input{}, err
	}
	input := Input{
		Source:    gtables.AIAgentRun_Source.Mailbox,
		MessageID: parsed.MessageID,
		From:      parsed.From,
		To:        parsed.To,
		Subject:   parsed.Subject,
		Date:      parsed.Date,
		Text:      parsed.Text,
		Raw:       raw,
		RawName:   name,
	}
	for _, attachment := range parsed.Attachments {
		input.Attachments = append(input.Attachments, Attachment{
			Name:      attachment.Name,
			MediaType: blobfile.Detect(attachment.Data),
			Data:      attachment.Data,
		})
	}
	if input.MessageID == "" {
		input.MessageID = fallbackMessageID(input, len(raw))
	}
	if input.RawName == "" {
		input.RawName = emailFileName(input.Subject)
	}
	return input, nil
}

// fallbackMessageID: an ID for an e-mail without Message-ID (From, Date, Subject and size)
func fallbackMessageID(input Input, size int) string {
	sum := sha256.Sum256([]byte(input.From + "\x00" + input.Date.UTC().Format(time.RFC3339) + "\x00" + input.Subject + "\x00" + string(rune(size))))
	return "sha256:" + hex.EncodeToString(sum[:16])
}

// emailFileName: the file name an e-mail is kept and attached under
func emailFileName(subject string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < ' ' {
			return '_'
		}
		return r
	}, strings.TrimSpace(subject))
	if name == "" {
		name = "e-mail"
	}
	return truncate(name, 100) + ".eml"
}

// tryInput: the input of Try on Text or File — an .eml file is read as the e-mail it is; another
// file is the e-mail's attachment and the text its text
func tryInput(try tables.AIAgentTryInput) (Input, error) {
	var input Input
	if len(try.File) > 0 && strings.EqualFold(filepath.Ext(try.FileName), ".eml") {
		parsed, err := EmailInput(try.File, try.FileName)
		if err != nil {
			return Input{}, err
		}
		input = parsed
		if try.Text != "" {
			input.Text = try.Text + "\n\n" + input.Text
		}
	} else {
		input = Input{Text: try.Text, Subject: "Try", Date: time.Now()}
		if len(try.File) > 0 {
			input.Attachments = []Attachment{{Name: try.FileName, MediaType: blobfile.Detect(try.File), Data: try.File}}
			input.Raw = try.File
			input.RawName = try.FileName
			input.Subject = "Try: " + try.FileName
		} else {
			// a pasted text is the e-mail itself: kept and attached as a text file, so a skill that
			// attaches the e-mail works the same as on a real one
			input.Raw = []byte(try.Text)
			input.RawName = "Try.txt"
		}
	}
	input.Source = gtables.AIAgentRun_Source.Try
	if try.From != "" {
		input.From = try.From
	}
	input.MessageID = "try-" + time.Now().UTC().Format("20060102T150405.000000000")
	input.DryRun = try.DryRun
	return input, nil
}
