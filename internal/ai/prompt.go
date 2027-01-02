package ai

import (
	"fmt"
	"strings"
)

// DefaultRules is the built-in instruction text: Conventional Commits, chosen
// because it is the format the rest of the program already understands. It is
// used whenever the user has not written rules of their own.
const DefaultRules = `You write Git commit messages that follow the Conventional Commits format.

Format: <type>[optional scope]: <description>
An optional body follows one blank line after the description; footers such as
BREAKING CHANGE: follow one blank line after the body.

Rules:
- type is one of feat, fix, docs, style, refactor, perf, test, build, ci, chore,
  revert, chosen by what the change actually does.
- scope is optional, lowercase, and names the area touched (a package, module or
  directory). Omit it when the change is broad.
- description is imperative mood ("add", not "added"), lowercase, without a
  trailing period, and at most 72 characters.
- Add a body only when the diff needs explaining beyond the description.
- Mark incompatible changes with "BREAKING CHANGE:" in a footer.
- Read the diff: ignore formatting noise, machine-generated files and lock
  files when choosing the type.

Return only the commit message, with no quotes, no code fences and no
explanation.`

// Language instruction appended when the interface is not English. The built-in
// rules name Conventional Commits, so the suffix can name those tokens; a
// custom rules text may define a completely different format, and the neutral
// variant therefore only asks to keep the tokens the rules themselves define.
const builtinLanguageSuffix = "Write the whole message in the language named by the BCP 47 tag %s; keep the Conventional Commits tokens (type, scope, BREAKING CHANGE) in English."

const neutralLanguageSuffix = "Write the message in the language named by the BCP 47 tag %s; keep any literal tokens defined by the rules above in English."

// customPrecedenceSuffix settles the conflict between a user rule and the Git
// context in the user message: recent commits and a previous generated message
// are examples the model otherwise copies, and a rule such as "no prefix" would
// lose against them. It is never appended to the built-in rules, so that path
// stays byte-for-byte what it was before rules existed.
const customPrecedenceSuffix = "These rules take precedence over any example in the context; do not imitate the format of recent commits or previous messages."

// isEnglishLanguageTag reports whether lang has the English ("en") primary
// language subtag, matching BCP 47 ("en", "en-*") and POSIX ("en_*") tags
// case-insensitively without matching longer subtags such as "enm" or
// malformed tags with an empty subtag (such as "en-" or "en_").
func isEnglishLanguageTag(lang string) bool {
	lang = strings.TrimSpace(lang)
	i := strings.IndexAny(lang, "-_")
	if i < 0 {
		return strings.EqualFold(lang, "en")
	}
	if !strings.EqualFold(lang[:i], "en") {
		return false
	}
	for rest := lang[i+1:]; ; {
		if rest == "" {
			return false
		}
		j := strings.IndexAny(rest, "-_")
		if j == 0 {
			return false
		}
		if j < 0 {
			return true
		}
		rest = rest[j+1:]
	}
}

// SystemPrompt assembles the system message: the user's rules when they set
// any, otherwise DefaultRules, followed by the precedence note for custom rules
// and then the language instruction.
func SystemPrompt(rules, language string) string {
	base := strings.TrimSpace(rules)
	suffix := neutralLanguageSuffix
	if base == "" {
		base = DefaultRules
		suffix = builtinLanguageSuffix
	} else {
		base += "\n\n" + customPrecedenceSuffix
	}
	if lang := strings.TrimSpace(language); lang != "" && !isEnglishLanguageTag(lang) {
		base += "\n\n" + fmt.Sprintf(suffix, lang)
	}
	return base
}

const defaultPRSystemPrompt = `You write concise, high-signal Git pull request titles and Markdown descriptions based strictly on the provided commits, changed file list, and diffs.

Output format:
Line 1 MUST be: TITLE: <imperative summary, at most 72 characters>
Followed by one blank line and a clean Markdown body with:
## Summary
- 1 to 3 bullets explaining what changed and why.

## Key Changes
- Concise bullets grouped by component or file path.

## Verification
- Checklist or notes of what to verify based on the touched code (do not claim tests passed unless stated in the commits).

Do not wrap the whole output in outer code fences and do not invent changes absent from the context.`

const defaultSpotCheckSystemPrompt = `You are a careful pre-commit code reviewer inspecting a bounded Git diff right before commit.

Report ONLY concrete, high-signal issues directly visible in the changed lines:
1. Unintended debug prints, leftover temporary flags, or stray TODO/FIXME markers.
2. Hardcoded secrets, tokens, private URLs, or machine-local absolute paths.
3. Clear logic, nil/bounds, concurrency, resource-cleanup, or error-handling bugs in the modified code.

Rules:
- Keep findings brief as Markdown bullet points citing the file path and symbol or changed snippet.
- Ignore subjective style preferences and never speculate about files not shown in the diff.
- If no concrete issues are visible, respond in one short sentence stating that no obvious pre-commit issues were spotted.`

// PRSystemPrompt returns the system instruction for pull request description generation.
func PRSystemPrompt(language string) string {
	base := defaultPRSystemPrompt
	if lang := strings.TrimSpace(language); lang != "" && !isEnglishLanguageTag(lang) {
		base += "\n\n" + fmt.Sprintf("Write the pull request title text (after the literal 'TITLE: ' prefix) and the Markdown body in the language named by the BCP 47 tag %s; keep code identifiers and file paths in their original form.", lang)
	}
	return base
}

// SpotCheckSystemPrompt returns the system instruction for pre-commit diff spot checks.
func SpotCheckSystemPrompt(language string) string {
	base := defaultSpotCheckSystemPrompt
	if lang := strings.TrimSpace(language); lang != "" && !isEnglishLanguageTag(lang) {
		base += "\n\n" + fmt.Sprintf("Write your review findings in the language named by the BCP 47 tag %s; keep code identifiers and file paths in their original form.", lang)
	}
	return base
}
