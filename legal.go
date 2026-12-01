// Package goeasyerp holds the files every copy of GoEasyERP ships with, built into the program
// so the app shows exactly what the repository holds (About: the licence).
package goeasyerp

import _ "embed"

// License is the text of the LICENSE file
//
//go:embed LICENSE
var License string
