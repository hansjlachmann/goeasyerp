package codeunits

import "testing"

// After posting, a journal that moved on to another batch (a numbered batch emptied by the
// posting) opens that batch on the template's page; posted in the same batch, the page stays
func TestJnlPostedMessageFollowsTheNewBatch(t *testing.T) {
	moved := jnlPostedMessage(1, "TEST02", "TEST01", "ITEM", 40)
	if moved.OpenPage == nil {
		t.Fatal("posted into a new batch: no page to open")
	}
	if moved.OpenPage.PageID != 40 || moved.OpenPage.Params["template"] != "ITEM" || moved.OpenPage.Params["batch"] != "TEST02" {
		t.Errorf("open page %+v, want page 40 with template ITEM and batch TEST02", moved.OpenPage)
	}
	same := jnlPostedMessage(1, "DEFAULT", "DEFAULT", "ITEM", 40)
	if same.OpenPage != nil {
		t.Errorf("posted in the same batch: the page opens %+v", same.OpenPage)
	}
	nothing := jnlPostedMessage(0, "TEST02", "TEST01", "ITEM", 40)
	if nothing.OpenPage != nil {
		t.Errorf("nothing posted: the page opens %+v", nothing.OpenPage)
	}
	noPage := jnlFollowBatch(moved, 0, "ITEM", "TEST02")
	if noPage.OpenPage != moved.OpenPage {
		t.Error("a template without a page changed the result")
	}
}
