package gitcli

import (
	"testing"

	"viff/internal/domain"
)

func TestParseBisectLogUnquotedAndQuotedFormats(t *testing.T) {
	const (
		goodSHA = "1db340a43fd363b2f2e821489c24874f1e32410d"
		badEnd  = "fc96b9c70a14f7b00960cd18bb35d0932481359d"
		culprit = "d129759fc05971a2cdecd35ed1736af18a669549"
		skipSHA = "cdc8bda8fda5d2dd740ad6abc30ca65dc1975842"
	)

	t.Run("legacy unquoted first bad commit", func(t *testing.T) {
		logText := "# bad: [" + badEnd + "] Step 5\n" +
			"# good: [" + goodSHA + "] Step 0\n" +
			"# skip: [" + skipSHA + "] Step 4\n" +
			"# first bad commit: [" + culprit + "] Step 3 commit\n"
		var st domain.BisectStatus
		ParseBisectLog(logText, &st)
		if st.FirstBad != culprit || st.FirstBadSubject != "Step 3 commit" {
			t.Fatalf("FirstBad = (%q, %q), want (%q, %q)", st.FirstBad, st.FirstBadSubject, culprit, "Step 3 commit")
		}
		if st.Marks[goodSHA] != domain.BisectGood || st.Marks[badEnd] != domain.BisectBad || st.Marks[skipSHA] != domain.BisectSkip {
			t.Fatalf("unexpected marks: %+v", st.Marks)
		}
	})

	t.Run("git 2.56 quoted first 'bad' commit with CRLF", func(t *testing.T) {
		logText := "# bad: [" + badEnd + "] Step 5\r\n" +
			"# good: [" + goodSHA + "] Step 0\r\n" +
			"# bad: [" + culprit + "] Step 3 commit\r\n" +
			"git bisect bad " + culprit + "\r\n" +
			"# first 'bad' commit: [" + culprit + "] Step 3 commit\r\n"
		var st domain.BisectStatus
		ParseBisectLog(logText, &st)
		if st.FirstBad != culprit || st.FirstBadSubject != "Step 3 commit" {
			t.Fatalf("FirstBad = (%q, %q), want (%q, %q)", st.FirstBad, st.FirstBadSubject, culprit, "Step 3 commit")
		}
	})

	t.Run("custom new/old terms and ambiguous skipped candidates", func(t *testing.T) {
		var ambiguous domain.BisectStatus
		ParseBisectLog("# only skipped commits left to test\n# possible first 'bad' commit: ["+culprit+"] Step 3\n", &ambiguous)
		if ambiguous.FirstBad != "" {
			t.Fatalf("possible first bad commit must not set confirmed FirstBad: %+v", ambiguous)
		}

		var custom domain.BisectStatus
		ParseBisectLog("# old: ["+goodSHA+"] Base\n# new: ["+culprit+"] Change\n# first 'new' commit: ["+culprit+"] Change\n", &custom)
		if custom.FirstBad != culprit || custom.Marks[goodSHA] != domain.BisectGood || custom.Marks[culprit] != domain.BisectBad {
			t.Fatalf("custom terms parsed as %+v", custom)
		}
	})
}

func TestParseBisectCulpritUnquotedAndQuotedStdout(t *testing.T) {
	const sha = "d129759fc05971a2cdecd35ed1736af18a669549"
	cases := []struct {
		name   string
		stdout string
		want   string
	}{
		{
			name:   "legacy unquoted",
			stdout: sha + " is the first bad commit\ncommit " + sha + "\n",
			want:   sha,
		},
		{
			name:   "git 2.56 single-quoted with CRLF",
			stdout: sha + " is the first 'bad' commit\r\ncommit " + sha + "\r\n",
			want:   sha,
		},
		{
			name:   "custom term",
			stdout: sha + " is the first 'new' commit\n",
			want:   sha,
		},
		{
			name:   "still bisecting",
			stdout: "Bisecting: 2 revisions left to test after this (roughly 1 step)\n[" + sha + "] Step 2\n",
			want:   "",
		},
	}
	for _, tc := range cases {
		if got := ParseBisectCulprit(tc.stdout); got != tc.want {
			t.Errorf("%s: ParseBisectCulprit(%q) = %q, want %q", tc.name, tc.stdout, got, tc.want)
		}
	}
}
