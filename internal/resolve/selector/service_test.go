package selector

import "testing"

func TestLabelsMatch(t *testing.T) {
	if !LabelsMatch(map[string]string{"app": "frontend"}, map[string]string{"app": "frontend", "tier": "web"}) {
		t.Fatal("expected selector to match labels")
	}
	if LabelsMatch(map[string]string{"app": "frontend", "tier": "api"}, map[string]string{"app": "frontend", "tier": "web"}) {
		t.Fatal("expected selector mismatch")
	}
}

func TestLabelsMatchRequiresPresentKeyForEmptyValue(t *testing.T) {
	selector := map[string]string{"app": "frontend", "tier": ""}
	if LabelsMatch(selector, map[string]string{"app": "frontend"}) {
		t.Fatal("a missing tier must not match an empty tier")
	}
	if !LabelsMatch(selector, map[string]string{"app": "frontend", "tier": ""}) {
		t.Fatal("an explicitly empty tier should match")
	}
}
