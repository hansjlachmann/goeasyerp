package apitoken

import (
	"strings"
	"testing"
)

func TestNewParseMatches(t *testing.T) {
	id, token, hash, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(token, Prefix+id+"_") || len(id) != 16 {
		t.Fatalf("token %q id %q", token, id)
	}
	if strings.Contains(hash, token[len(Prefix)+len(id)+1:]) {
		t.Fatal("the hash holds the secret")
	}
	gotID, secret, ok := Parse(token)
	if !ok || gotID != id || !Matches(secret, hash) {
		t.Fatalf("parse %q: %q %v", token, gotID, ok)
	}
	if Matches(secret+"x", hash) || Matches(strings.Repeat("A", len(secret)), hash) {
		t.Fatal("a wrong secret matches")
	}
	_, other, _, _ := New()
	if other == token {
		t.Fatal("two tokens alike")
	}
}

func TestParseRefusesMalformed(t *testing.T) {
	_, token, _, _ := New()
	for _, bad := range []string{"", "gee_", "gee_abc_def", token[:len(token)-1], token + "A",
		"xyz_" + token[4:], strings.Replace(token, "_", "-", 2), "gee_" + strings.Repeat("1", 16) + "_" + token[21:]} {
		if _, _, ok := Parse(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestFromHeader(t *testing.T) {
	if tok, ok := FromHeader("Bearer gee_abc"); !ok || tok != "gee_abc" {
		t.Fatal(tok, ok)
	}
	if tok, ok := FromHeader("bearer  gee_abc "); !ok || tok != "gee_abc" {
		t.Fatal(tok, ok)
	}
	for _, h := range []string{"", "Basic gee_abc", "Bearer xyz", "Bearer"} {
		if _, ok := FromHeader(h); ok {
			t.Errorf("%q taken", h)
		}
	}
}
