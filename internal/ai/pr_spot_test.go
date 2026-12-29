package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestParsePRDraftFormatsAndPreservesInnerCodeBlocks(t *testing.T) {
	raw := "TITLE: feat(image): add 4-mode image diff\n\n## Summary\n- Add swipe and pixel diff.\n\n## Verification\n```sh\ngo test ./...\n```"
	draft := ParsePRDraft(raw)
	if draft.Title != "feat(image): add 4-mode image diff" {
		t.Fatalf("Title = %q", draft.Title)
	}
	if !strings.Contains(draft.Body, "```sh\ngo test ./...\n```") {
		t.Fatalf("inner code fence was stripped:\n%s", draft.Body)
	}

	wrapped := "```markdown\n# fix: handle nil repo\n\n## Summary\n- Guard nil.\n```"
	wDraft := ParsePRDraft(wrapped)
	if wDraft.Title != "fix: handle nil repo" || !strings.Contains(wDraft.Body, "## Summary") {
		t.Fatalf("wrapped draft = %+v", wDraft)
	}
}

func TestPRDescriptionAndSpotCheckProtocols(t *testing.T) {
	var lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		lastBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		ans := "TITLE: feat: add branch summary\n\n## Summary\n- Summarize branch commits."
		if strings.Contains(lastBody, "pre-commit code reviewer") {
			ans = "- `main.go`: leftover debug `println` on line 12."
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + strconv.Quote(ans) + `}}]}`))
	}))
	defer srv.Close()

	cfg := Config{
		Protocol: ProtocolOpenAI,
		Endpoint: srv.URL,
		Model:    "local-test",
		Language: "zh-CN",
	}
	client := &Client{}
	pr, err := client.PRDescription(context.Background(), cfg, "Base: main\nHead: feat/x")
	if err != nil {
		t.Fatalf("PRDescription: %v", err)
	}
	if pr.Title != "feat: add branch summary" || !strings.Contains(pr.Body, "## Summary") {
		t.Fatalf("PRDraft = %+v", pr)
	}
	if !strings.Contains(lastBody, "zh-CN") {
		t.Fatalf("expected language tag in system prompt, body=%s", lastBody)
	}

	findings, err := client.SpotCheck(context.Background(), cfg, "Scope: staged\n+println(secret)")
	if err != nil {
		t.Fatalf("SpotCheck: %v", err)
	}
	if !strings.Contains(findings, "leftover debug") {
		t.Fatalf("SpotCheck findings = %q", findings)
	}
}
