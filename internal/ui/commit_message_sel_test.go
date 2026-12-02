package viffui

import (
	"testing"

	"viff/internal/domain"
)

func TestCommitFullMessage(t *testing.T) {
	if got := commitFullMessage(nil); got != "" {
		t.Fatalf("nil detail = %q, want empty", got)
	}
	d := &domain.CommitDetail{
		Commit: domain.Commit{Subject: "feat: add copy"},
		Body:   "feat: add copy\n\nline two\r\n",
	}
	if got, want := commitFullMessage(d), "feat: add copy\n\nline two"; got != want {
		t.Fatalf("commitFullMessage = %q, want %q", got, want)
	}
	onlySubj := &domain.CommitDetail{
		Commit: domain.Commit{Subject: "chore: subject only\n"},
	}
	if got, want := commitFullMessage(onlySubj), "chore: subject only"; got != want {
		t.Fatalf("subject fallback = %q, want %q", got, want)
	}
}

func TestParagraphJoins(t *testing.T) {
	cases := []struct {
		name  string
		para  string
		lines []string
		want  []string
	}{
		{
			name:  "english word wrap",
			para:  "alpha beta gamma",
			lines: []string{"alpha beta", "gamma"},
			want:  []string{"", " "},
		},
		{
			name:  "multi space wrap",
			para:  "alpha  beta",
			lines: []string{"alpha", "beta"},
			want:  []string{"", "  "},
		},
		{
			name:  "cjk wrap",
			para:  "中文提交信息测试换行",
			lines: []string{"中文提交", "信息测试换行"},
			want:  []string{"", ""},
		},
		{
			name:  "long token wrap",
			para:  "abcdefghij",
			lines: []string{"abcde", "fghij"},
			want:  []string{"", ""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := paragraphJoins(tc.para, tc.lines)
			if len(got) != len(tc.want) {
				t.Fatalf("len(joins) = %d, want %d (%v)", len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("joins[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestMsgSelText(t *testing.T) {
	rows := []commitMessageRow{
		{text: "feat: support copy", join: ""},
		{text: "commit message", join: " "},
		{text: "First paragraph", join: "\n\n"},
		{text: "continues here", join: " "},
		{text: "", join: "\n"},
		{text: "中文第一段", join: "\n"},
		{text: "连续换行", join: ""},
	}

	// Single-row partial selection with reversed anchor/focus.
	s := msgSel{
		set:    true,
		anchor: msgPos{row: 0, off: len("feat: support")},
		focus:  msgPos{row: 0, off: len("feat: ")},
	}
	if got, want := s.text(rows), "support"; got != want {
		t.Errorf("reversed single row = %q, want %q", got, want)
	}

	// Soft-wrapped English lines preserve single space without a newline.
	s = msgSel{
		set:    true,
		anchor: msgPos{row: 0, off: len("feat: ")},
		focus:  msgPos{row: 1, off: len("commit")},
	}
	if got, want := s.text(rows), "support copy commit"; got != want {
		t.Errorf("soft-wrapped english = %q, want %q", got, want)
	}

	// Crossing subject -> body -> blank line -> CJK soft wrap preserves exact newlines and CJK continuity.
	s = msgSel{
		set:    true,
		anchor: msgPos{row: 1, off: len("commit ")},
		focus:  msgPos{row: 6, off: len("连续")},
	}
	want := "message\n\nFirst paragraph continues here\n\n中文第一段连续"
	if got := s.text(rows); got != want {
		t.Errorf("cross-paragraph = %q, want %q", got, want)
	}

	// Empty / collapsed selection returns "".
	collapsed := msgSel{set: true, anchor: msgPos{row: 0, off: 2}, focus: msgPos{row: 0, off: 2}}
	if got := collapsed.text(rows); got != "" {
		t.Errorf("collapsed = %q, want empty", got)
	}
}

func TestUTF8WordSpan(t *testing.T) {
	line := "fix_issue_120: 支持复制 commit-msg"
	from, to := utf8WordSpan(line, 4) // inside fix_issue_120
	if got := line[from:to]; got != "fix_issue_120" {
		t.Errorf("ascii identifier word = %q, want %q", got, "fix_issue_120")
	}
	from, to = utf8WordSpan(line, len("fix_issue_120: ")+len("支"))
	if got := line[from:to]; got != "支持复制" {
		t.Errorf("cjk word = %q, want %q", got, "支持复制")
	}
	from, to = utf8WordSpan(line, len("fix_issue_120")) // ':' punctuation
	if from != to {
		t.Errorf("punctuation span = (%d, %d), want empty", from, to)
	}
}
