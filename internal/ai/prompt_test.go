package ai

import (
	"fmt"
	"strings"
	"testing"
)

// TestSystemPromptDefaultRules pins the built-in path: no rules means the
// built-in text, and no language means no suffix at all.
func TestSystemPromptDefaultRules(t *testing.T) {
	if got := SystemPrompt("", ""); got != DefaultRules {
		t.Fatalf("SystemPrompt(\"\", \"\") = %q, want the default rules", got)
	}
	// Whitespace only is a rule text the user never really wrote, so it keeps
	// the built-in rules instead of sending an empty system message.
	if got := SystemPrompt("  \n\t ", "en"); got != DefaultRules {
		t.Fatalf("whitespace rules = %q, want the default rules", got)
	}
	// English (and any en-* tag) is the wording the rules are already written
	// in, so no language instruction is appended.
	if got := SystemPrompt("", "en"); got != DefaultRules {
		t.Fatalf("SystemPrompt(\"\", \"en\") = %q, want the default rules", got)
	}
}

// TestSystemPromptBuiltinKeepsConventionalCommitsWording pins that the built-in
// path still names the Conventional Commits tokens: the suffix was written for
// that format and the output must stay what it was before rules existed.
func TestSystemPromptBuiltinKeepsConventionalCommitsWording(t *testing.T) {
	got := SystemPrompt("", "zh-CN")
	if !strings.HasPrefix(got, DefaultRules) {
		t.Fatalf("built-in rules are missing from the system prompt: %q", got)
	}
	if !strings.Contains(got, "BCP 47 tag zh-CN") {
		t.Fatalf("system prompt does not name the language: %q", got)
	}
	if !strings.Contains(got, "Conventional Commits tokens") {
		t.Fatalf("built-in path lost the Conventional Commits wording: %q", got)
	}
}

// TestSystemPromptCustomRules pins the neutral suffix: a user rule text may
// describe any format, so only the tokens the rules themselves define are kept
// in English.
func TestSystemPromptCustomRules(t *testing.T) {
	rules := "Use one short lowercase sentence, no prefix."
	got := SystemPrompt(rules, "zh-CN")
	if !strings.HasPrefix(got, rules) {
		t.Fatalf("system prompt does not start with the custom rules: %q", got)
	}
	if !strings.Contains(got, "zh-CN") {
		t.Fatalf("system prompt does not name the language: %q", got)
	}
	if strings.Contains(got, "Conventional Commits tokens") {
		t.Fatalf("custom rules kept the built-in wording: %q", got)
	}
	if !strings.Contains(got, customPrecedenceSuffix) {
		t.Fatalf("custom rules are not protected from the context examples: %q", got)
	}
}

// TestSystemPromptCustomRulesWithoutLanguage keeps a lone custom text intact:
// the system message is the rules, trimmed, followed by the precedence note
// that stops the context examples from overriding them.
func TestSystemPromptCustomRulesWithoutLanguage(t *testing.T) {
	want := "Use sentence case.\n\n" + customPrecedenceSuffix
	if got := SystemPrompt("\n  Use sentence case.  \n", ""); got != want {
		t.Fatalf("SystemPrompt custom rules = %q, want %q", got, want)
	}
}

// TestPromptBuildersEnglishLanguageTags pins case-insensitive BCP 47 / POSIX
// English primary subtag matching (en, en-*, en_*) and boundary checks so
// non-English subtags that merely begin with "en" (such as "enm") still get
// the language instruction across all prompt builders.
func TestPromptBuildersEnglishLanguageTags(t *testing.T) {
	customRules := "Use one short lowercase sentence, no prefix."
	customBase := customRules + "\n\n" + customPrecedenceSuffix

	cases := []struct {
		lang       string
		wantSuffix bool
	}{
		// Empty / whitespace: no language suffix.
		{lang: "", wantSuffix: false},
		{lang: " \t\n ", wantSuffix: false},

		// English primary subtag in various cases and separator forms.
		{lang: "en", wantSuffix: false},
		{lang: "EN", wantSuffix: false},
		{lang: "En", wantSuffix: false},
		{lang: "eN", wantSuffix: false},
		{lang: "en-US", wantSuffix: false},
		{lang: "EN-US", wantSuffix: false},
		{lang: "en-us", wantSuffix: false},
		{lang: "En-GB", wantSuffix: false},
		{lang: "en-Latn-US", wantSuffix: false},
		{lang: "  EN-US  ", wantSuffix: false},
		{lang: "en_US", wantSuffix: false},
		{lang: "EN_US", wantSuffix: false},
		{lang: "En_GB", wantSuffix: false},

		// Non-English tags, including tags starting with "en" without a subtag boundary
		// or malformed tags with an empty subtag after a separator.
		{lang: "zh-CN", wantSuffix: true},
		{lang: "ZH-CN", wantSuffix: true},
		{lang: "ja", wantSuffix: true},
		{lang: "  fr-FR  ", wantSuffix: true},
		{lang: "enm", wantSuffix: true},
		{lang: "ENM", wantSuffix: true},
		{lang: "enm-GB", wantSuffix: true},
		{lang: "enq", wantSuffix: true},
		{lang: "eng", wantSuffix: true},
		{lang: "en.US", wantSuffix: true},
		{lang: "-en", wantSuffix: true},
		{lang: "en-", wantSuffix: true},
		{lang: "EN-", wantSuffix: true},
		{lang: "en_", wantSuffix: true},
		{lang: "EN_", wantSuffix: true},
		{lang: "en- ", wantSuffix: true},
		{lang: "en--US", wantSuffix: true},
		{lang: "en-US-", wantSuffix: true},
	}

	for _, tc := range cases {
		trimmed := strings.TrimSpace(tc.lang)
		t.Run(fmt.Sprintf("%q", tc.lang), func(t *testing.T) {
			gotDefault := SystemPrompt("", tc.lang)
			gotCustom := SystemPrompt(customRules, tc.lang)
			gotPR := PRSystemPrompt(tc.lang)
			gotSpot := SpotCheckSystemPrompt(tc.lang)

			if !tc.wantSuffix {
				if gotDefault != DefaultRules {
					t.Errorf("SystemPrompt(\"\", %q) appended unexpected language suffix: %q", tc.lang, gotDefault)
				}
				if gotCustom != customBase {
					t.Errorf("SystemPrompt(custom, %q) appended unexpected language suffix: %q", tc.lang, gotCustom)
				}
				if gotPR != defaultPRSystemPrompt {
					t.Errorf("PRSystemPrompt(%q) appended unexpected language suffix: %q", tc.lang, gotPR)
				}
				if gotSpot != defaultSpotCheckSystemPrompt {
					t.Errorf("SpotCheckSystemPrompt(%q) appended unexpected language suffix: %q", tc.lang, gotSpot)
				}
				return
			}

			wantTag := "BCP 47 tag " + trimmed
			if wantDefault := DefaultRules + "\n\n" + fmt.Sprintf(builtinLanguageSuffix, trimmed); gotDefault != wantDefault {
				t.Errorf("SystemPrompt(\"\", %q) = %q, want %q", tc.lang, gotDefault, wantDefault)
			}
			if wantCustom := customBase + "\n\n" + fmt.Sprintf(neutralLanguageSuffix, trimmed); gotCustom != wantCustom {
				t.Errorf("SystemPrompt(custom, %q) = %q, want %q", tc.lang, gotCustom, wantCustom)
			}
			if !strings.HasPrefix(gotPR, defaultPRSystemPrompt+"\n\n") || !strings.Contains(gotPR, wantTag) {
				t.Errorf("PRSystemPrompt(%q) missing language instruction for %q: %q", tc.lang, trimmed, gotPR)
			}
			if !strings.HasPrefix(gotSpot, defaultSpotCheckSystemPrompt+"\n\n") || !strings.Contains(gotSpot, wantTag) {
				t.Errorf("SpotCheckSystemPrompt(%q) missing language instruction for %q: %q", tc.lang, trimmed, gotSpot)
			}
		})
	}
}
