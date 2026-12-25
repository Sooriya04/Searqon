package search

import "testing"

func TestAdjustParamsByIntent(t *testing.T) {
	// Navigational intent with default/unset limit should return 1
	lim, scrape := AdjustParamsByIntent(IntentNavigational, 0, true)
	if lim != 1 {
		t.Errorf("expected limit 1, got %d", lim)
	}

	lim, scrape = AdjustParamsByIntent(IntentNavigational, 1, false)
	if lim != 1 || scrape != false {
		t.Errorf("expected (1, false), got (%d, %v)", lim, scrape)
	}

	// Navigational intent with explicit limit > 1 must NOT be clamped to 1
	lim, scrape = AdjustParamsByIntent(IntentNavigational, 5, true)
	if lim != 5 || !scrape {
		t.Errorf("expected (5, true), got (%d, %v)", lim, scrape)
	}

	// Informational intent preserves limit and scrape
	lim, scrape = AdjustParamsByIntent(IntentInformational, 10, true)
	if lim != 10 || !scrape {
		t.Errorf("expected (10, true), got (%d, %v)", lim, scrape)
	}
}

func TestClassifyIntent_WordBoundaries(t *testing.T) {
	nonAcademic := []string{
		"what am i doing",
		"best 4k wallpaper",
		"waterproof jacket",
	}
	for _, q := range nonAcademic {
		if got := ClassifyIntent(q); got == IntentAcademic {
			t.Errorf("ClassifyIntent(%q) = academic, expected non-academic", q)
		}
	}

	if got := ClassifyIntent("arxiv transformer paper"); got != IntentAcademic {
		t.Errorf("expected academic for 'arxiv transformer paper', got %s", got)
	}
	if got := ClassifyIntent("what is a research paper?"); got != IntentAcademic {
		t.Errorf("expected academic for 'what is a research paper?', got %s", got)
	}
	if got := ClassifyIntent("how to install golang"); got != IntentInformational {
		t.Errorf("expected informational for 'how to install golang', got %s", got)
	}
}
