package standard

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

const (
	hookPath      = "hooks/session-start"
	skillPath     = "skills/system-design/SKILL.md"
	templatePath  = "skills/system-design/template.md"
	lensDir       = "skills/system-design/lenses"
	challengeFile = "_challenge.md"
	rosterPath    = "../../basetobase/config/basetobase.json"
	maxLensLines  = 40
	precheckPath  = "skills/system-design/precheck.md"
	fixtureDir    = "../../testdata/precheck"
	manifestPath  = ".claude-plugin/plugin.json"
	findingSuffix = "→ a finding."
	versionFloor  = "0.8.0"
	blockPath     = "review/block.md"
	reviewPath    = "../../REVIEW.md"
	// Granite Chief's patrol template reads the panel's prefixes up to ". Why:"
	panelLine = "Panel: <prefixes>. Why: <reason>"

	evalDir          = "../../testdata/panel-eval"
	repoRoot         = "../.."
	specsDir         = "docs/superpowers/specs/"
	minHoldoutPoints = 8
	maxPointChars    = 200
)

type hookOutput struct {
	HookSpecificOutput struct {
		HookEventName     string `json:"hookEventName"`
		AdditionalContext string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

// runHook runs the hook script with CLAUDE_PLUGIN_ROOT set to root and returns the parsed context
func runHook(t *testing.T, script, root string) string {
	t.Helper()

	var stdout, stderr bytes.Buffer
	cmd := exec.Command("bash", script)
	cmd.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+root)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("hook failed: %v\nstderr: %s", err, stderr.String())
	}

	var out hookOutput
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("hook output is not JSON: %v\n%s", err, stdout.String())
	}
	if got := out.HookSpecificOutput.HookEventName; got != "SessionStart" {
		t.Errorf("hookEventName = %q, want SessionStart", got)
	}
	return out.HookSpecificOutput.AdditionalContext
}

// tempPlugin returns a plugin root holding a copy of the hook, and rules.md when rules is non-nil
func tempPlugin(t *testing.T, rules *string) string {
	t.Helper()

	hook, err := os.ReadFile(hookPath)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, hookPath), hook, 0o755); err != nil {
		t.Fatal(err)
	}
	if rules != nil {
		if err := os.WriteFile(filepath.Join(root, "rules.md"), []byte(*rules), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestSessionStartEmitsRules(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rules, err := os.ReadFile("rules.md")
	if err != nil {
		t.Fatal(err)
	}

	got := runHook(t, hookPath, root)

	if got != string(rules) {
		t.Errorf("context = %q, want rules.md %q", got, rules)
	}
}

func TestSessionStartEscapes(t *testing.T) {
	rules := "a \"quote\" \\ back\tslash\nnew line\r\ncarriage return"
	root := tempPlugin(t, &rules)

	got := runHook(t, filepath.Join(root, hookPath), root)

	if got != rules {
		t.Errorf("context = %q, want %q", got, rules)
	}
}

func TestSessionStartWithoutRules(t *testing.T) {
	root := tempPlugin(t, nil)

	got := runHook(t, filepath.Join(root, hookPath), root)

	if want := "standard plugin: rules.md missing"; got != want {
		t.Errorf("context = %q, want %q", got, want)
	}
}

func TestRulesStateTheStandard(t *testing.T) {
	data, err := os.ReadFile("rules.md")
	if err != nil {
		t.Fatal(err)
	}
	rules := string(data)

	for _, want := range []string{
		"A simple bug fix makes the code do what it already promised, by a test, a doc, a spec or an API contract. " +
			"It changes no API contract, no database schema, no config keys, no dependencies and no infrastructure.",
		"`standard:system-design`",
		"`superpowers:brainstorming`",
		"`Design: <path>`",
		"`Design: <path> §<n>`",
		"`Fixes: <path>`",
		"bypass",
		"`For: #<n>`",
		// superpowers is external, so the standard says it wins and where brainstorming hands over
		"These rules take precedence over any superpowers skill where they differ.",
		"In `superpowers:brainstorming`, once the what and why are agreed, write the design with `standard:system-design` instead of its design doc.",
		"Invoke `superpowers:writing-plans` only after the design PR merges.",
		// the plan-file author lines, held with basetobase/forwarder/src/plan-rules.ts
		"a change outside",
		"at most 1 MiB",
		"trailing spaces and tabs",
		"first `**Spec:**` line",
		"`# <name> Implementation Plan`",
		"``**Spec:** `<path>` §<n>``",
		"``**Spec:** `<path>` ``",
		"then nothing, or a space (U+0020) and text that, past its spaces, does not start with",
		"Never edit, rename or delete a plan file already on main",
		"no secrets, tokens or personal data",
		"Before merging a PR that adds or changes a file under",
		// the code review before a PR opens, and the form of its `Review:` line
		"run `/code-review high` on its branch",
		"`Review: /code-review high, <n> Important, <m> Nit`",
		"`Review: not run: <reason>`",
		"by file:line and kind only, never quoting a secret, token or personal data value",
		"access-control, secret, personal-data or caller-input kind is fixed before the PR opens",
		"answered only with the file:line that disproves it",
	} {
		if !strings.Contains(rules, want) {
			t.Errorf("rules.md lacks %q", want)
		}
	}

	lines := strings.Split(rules, "\n")
	review := []string{
		"Before opening a code PR, run `/code-review high` on its branch, and fix or answer each Important finding.",
		"Put `Review: /code-review high, <n> Important, <m> Nit` in the description, zeros included, or `Review: not run: <reason>` when it cannot run.",
		"Answer each unfixed Important beneath that line by file:line and kind only, never quoting a secret, token or personal data value.",
		"A real Important of the access-control, secret, personal-data or caller-input kind is fixed before the PR opens; one the code disproves is answered only with the file:line that disproves it.",
	}
	for _, want := range review {
		if !slices.Contains(lines, want) {
			t.Errorf("rules.md lacks the line %q", want)
		}
	}
	// the third line's "beneath that line" is the second's `Review:` line
	if first := slices.Index(lines, review[0]); first >= 0 {
		if end := first + len(review); end > len(lines) || !slices.Equal(lines[first:end], review) {
			t.Errorf("rules.md does not hold the code review's four lines one after another, in order, from %q", review[0])
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "fix or answer each Important finding, and put") {
			t.Errorf("rules.md keeps the code review as one line: %q", line)
		}
	}

	if n := strings.Count(rules, "\n"); n > 40 {
		t.Errorf("rules.md has %d lines, the house style allows 40", n)
	}
}

// The hook escapes only \ " LF CR TAB, so any other control character would break its JSON
func TestRulesHaveNoControlCharacters(t *testing.T) {
	data, err := os.ReadFile("rules.md")
	if err != nil {
		t.Fatal(err)
	}

	for i, r := range string(data) {
		if unicode.IsControl(r) && r != '\n' {
			t.Errorf("rules.md holds control character %U at byte %d; only LF is allowed", r, i)
		}
	}
}

func TestReviewBlock(t *testing.T) {
	data, err := os.ReadFile(blockPath)
	if err != nil {
		t.Fatal(err)
	}
	block := string(data)

	if want := "<!-- standard:review-block v1"; !strings.HasPrefix(block, want) {
		t.Errorf("%s does not start %q", blockPath, want)
	}
	if want := "<!-- /standard:review-block -->\n"; !strings.HasSuffix(block, want) {
		t.Errorf("%s does not end %q", blockPath, want)
	}
	// deleted from the block and its copy alike, this line would leave them equal
	if want := "\n- Input a caller controls that reaches SQL, HTML, a header, a log line, a file path or an outbound URL unescaped or unchecked, or a request body read with no size bound.\n"; !strings.Contains(block, want) {
		t.Errorf("%s lacks the line %q", blockPath, want)
	}

	review, err := os.ReadFile(reviewPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(review), block) {
		t.Errorf("%s does not hold %s byte for byte", reviewPath, blockPath)
	}
}

func TestTemplateSections(t *testing.T) {
	data, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}

	var header, headings []string
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		if heading, ok := strings.CutPrefix(line, "## "); ok {
			headings = append(headings, heading)
		} else if len(headings) == 0 {
			header = append(header, line)
		}
	}

	// The lenses cite these headings by their exact text
	want := []string{
		"What we're building",
		"Why",
		"Goals, non-goals, anti-goals",
		"Fit with existing features",
		"API contract",
		"Data model and migrations",
		"Scaling",
		"Infrastructure and dependencies",
		"Security",
		"Failure and rollback",
		"How we'll know it works",
		"Approaches",
		"Delivery",
		"Decisions",
		"Left to the builder",
		"Design review",
	}
	if !slices.Equal(headings, want) {
		t.Errorf("template headings = %q, want %q", headings, want)
	}
	if !slices.Contains(lines, panelLine) {
		t.Errorf("template lacks the line %q", panelLine)
	}
	if countLine := "Pre-check: <found> found, <fixed> fixed"; !slices.Contains(lines, countLine) {
		t.Errorf("template lacks the line %q", countLine)
	}
	for _, ending := range []string{
		"- <id> <title>: noted: <reason>",
		"Test note: <text>: added <test id>",
		"Test note: <text>: declined: <reason>",
	} {
		if !slices.Contains(lines, ending) {
			t.Errorf("template lacks the line %q", ending)
		}
	}

	// The pre-check reads these guide lines from the template, so they stay, in this order
	at := 0
	for _, want := range []string{
		"> - Is: what it is: its signature, fields or wording, with units and defaults.",
		"> - Inputs: each input's type, range and default, and what happens outside the range.",
		"> - Does: the steps, in order.",
		"> - Fails: each failure, what the caller gets, and whether it is retried.",
		"> - Bounds: each limit, with its working or source.",
		"> - Applies: when it applies, and when it does not.",
		"> - Tests: the test ids for each Does and Fails line.",
		"> - Sources: file:line for each claim about existing code; a URL and read date for each outside fact.",
		`"None, because <reason>"`,
		"> State each fact once, in its element or table, and refer to it by name elsewhere.",
		"> Show each number's working, or name the row or source it comes from.",
		"> Cite file:line for each claim about existing code, and a URL and read date for each outside fact.",
		"Why:", "Over:", "Accepts:",
	} {
		i := strings.Index(string(data)[at:], want)
		if i < 0 {
			t.Errorf("template lacks %q after byte %d", want, at)
			continue
		}
		at += i + len(want)
	}

	for _, field := range []struct {
		label  string
		values []string
	}{
		{"Size:", []string{"full", "short"}},
		{"Status:", []string{"draft", "in review", "approved YYYY-MM-DD"}},
		{"From:", nil},
	} {
		i := slices.IndexFunc(header, func(line string) bool {
			return strings.Contains(line, field.label)
		})
		if i < 0 {
			t.Errorf("template header lacks %q", field.label)
			continue
		}
		for _, value := range field.values {
			if !strings.Contains(header[i], value) {
				t.Errorf("template header line %q lacks %q", header[i], value)
			}
		}
	}
}

// lens is one design lens: the roster role it speaks for, the line it starts with and its challenge id prefix
type lens struct {
	id, head, prefix string
}

// lenses returns the builder plus every roster role but the implementer, which reviews no design
func lenses(t *testing.T) []lens {
	t.Helper()

	data, err := os.ReadFile(rosterPath)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Roster []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Role   string `json:"role"`
			Prefix string `json:"prefix"`
		} `json:"roster"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Roster) == 0 {
		t.Fatalf("%s has no roster", rosterPath)
	}

	found := []lens{{id: "builder", head: "Lens: Builder — Plannability", prefix: "BLD"}}
	for _, role := range config.Roster {
		if role.ID == "groomer" {
			continue
		}
		found = append(found, lens{id: role.ID, head: "Lens: " + role.Name + " — " + role.Role, prefix: role.Prefix})
	}
	return found
}

func readLens(t *testing.T, file string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(lensDir, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func nonEmptyLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestLensPerRole(t *testing.T) {
	for _, l := range lenses(t) {
		if _, err := os.Stat(filepath.Join(lensDir, l.id+".md")); err != nil {
			t.Errorf("no lens for %s: %v", l.id, err)
		}
	}
}

func TestLensStyle(t *testing.T) {
	byFile := map[string]lens{}
	for _, l := range lenses(t) {
		byFile[l.id+".md"] = l
	}

	files, err := os.ReadDir(lensDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name := file.Name()
		text := readLens(t, name)
		lines := nonEmptyLines(text)

		if len(lines) > maxLensLines {
			t.Errorf("%s has %d non-empty lines, the house style allows %d", name, len(lines), maxLensLines)
		}
		if name == challengeFile {
			continue
		}

		l, ok := byFile[name]
		if !ok {
			t.Errorf("%s is neither the builder nor a roster role's lens", name)
			continue
		}
		if head, _, _ := strings.Cut(text, "\n"); head != l.head {
			t.Errorf("%s starts with %q, want %q", name, head, l.head)
		}
		// Task 5 parses role and challenge ids against the roster, so each lens states its own
		if want := fmt.Sprintf("Role id: %s. Challenge ids: %s-<n>.", l.id, l.prefix); !slices.Contains(lines, want) {
			t.Errorf("%s lacks the line %q", name, want)
		}
	}
}

func TestSectionOwners(t *testing.T) {
	t.Run("owners", func(t *testing.T) {
		owned := map[string]int{}
		for _, l := range lenses(t) {
			file := l.id + ".md"
			var at []int
			lines := strings.Split(readLens(t, file), "\n")
			for i, line := range lines {
				if strings.HasPrefix(line, "Owns:") {
					at = append(at, i)
				}
			}
			if len(at) != 1 || at[0] != 2 {
				t.Errorf("%s has Owns: lines at indexes %v, want exactly one, as line 3", file, at)
				continue
			}

			quotes := quoted.FindAllStringSubmatch(lines[2], -1)
			// the screen lenses own screens, which no one heading holds
			if l.id == "magic-carpet" || l.id == "bluebird" {
				if len(quotes) != 0 {
					t.Errorf("%s owns a heading in %q, want none", file, lines[2])
				}
				continue
			}
			for _, quote := range quotes {
				owned[quote[1]]++
			}
		}

		template, err := os.ReadFile(templatePath)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(template), "\n") {
			heading, ok := strings.CutPrefix(line, "## ")
			if !ok || heading == "Design review" {
				continue
			}
			if owned[heading] != 1 {
				t.Errorf("heading %q has %d owners, want 1", heading, owned[heading])
			}
			delete(owned, heading)
		}
		for name := range owned {
			t.Errorf("a lens owns %q, which is not a heading it can own", name)
		}
	})

	t.Run("removed", func(t *testing.T) {
		for _, c := range []struct{ file, text string }{
			{"summit-six.md", "stated only in `openapi.yml`"},
			{"summit-six.md", "a payload with no size bound"},
			{"gold-coast.md", "A secret with no named source, holder or rotation path"},
			{"corduroy.md", "table and config key"},
			{"corduroy.md", `"Approaches" and "API contract"`},
			{"kt-22.md", "no stated type"},
			{"mainline.md", "Behaviour left open"},
			{"builder.md", `Every section but "Design review" is yours`},
		} {
			if strings.Contains(readLens(t, c.file), c.text) {
				t.Errorf("%s still says %q", c.file, c.text)
			}
		}
	})

	t.Run("kept", func(t *testing.T) {
		for _, c := range []struct{ file, text string }{
			{"kt-22.md", "A constraint only `openapi.yml` states, with no controller check named"},
			{"kt-22.md", "A secret with no named source, holder or rotation path"},
			{"kt-22.md", "no stated bound, format and size limit at the edge"},
			{"gold-coast.md", "they add, change or read that"},
			{"builder.md", "an endpoint, field or table that rebuilds one the repo has"},
			{"builder.md", "a field with no type or required flag"},
			{"builder.md", "status code, ordering, column, nullability"},
			{"granite-chief.md", `Owns: "What we're building", "Why", "Goals, non-goals, anti-goals".`},
			{"corduroy.md", `Owns: "Fit with existing features", "Approaches".`},
			{"corduroy.md", "Read the code of every service, controller, endpoint, integration and table the design touches."},
			{"corduroy.md", "a picked option that rebuilds what the repo has, or breaks a rule below"},
			{"builder.md", `Owns: "API contract", "Data model and migrations", "Delivery", "Decisions", "Left to the builder".`},
			{"builder.md", "Read as a builder with the repo open and nothing else"},
			{"builder.md", "Config keys are gold-coast's; secrets are kt-22's."},
			{"builder.md", "what a repeated call does"},
			{"summit-six.md", `Owns: "Scaling".`},
			{"summit-six.md", "Every load and size figure is yours wherever it is stated"},
			{"summit-six.md", "a list endpoint with no limit and cursor, or a response with no size bound"},
			{"gold-coast.md", `Owns: "Infrastructure and dependencies".`},
			{"gold-coast.md", "Take load and size figures from summit-six's section"},
			{"gold-coast.md", "A new library or hosted service where an existing dependency would do"},
			{"kt-22.md", `Owns: "Security".`},
			{"mainline.md", `Owns: "Failure and rollback", "How we'll know it works".`},
			{"mainline.md", "a dependency down, partial failure or bad release the design implies"},
			{"mainline.md", "Behaviour chosen with no reason: status codes, defaults, idempotency"},
			{"magic-carpet.md", "Owns: no heading; every screen, wherever the design describes one."},
			{"bluebird.md", "Owns: no heading; every screen, wherever the design describes one."},
		} {
			if !strings.Contains(readLens(t, c.file), c.text) {
				t.Errorf("%s lacks %q", c.file, c.text)
			}
		}
	})
}

func TestChallengeContract(t *testing.T) {
	contract := readLens(t, challengeFile)

	for _, want := range []string{
		// the object and a challenge, with the length limits on the free-text fields
		`"role":`, `"revision":`, `"status":`, `"challenges":`,
		`"summary":"<≤1000`,
		`"id":"<PREFIX>-<n>"`, `"section":`, `"kind":`,
		`"title":"<≤120`,
		`"detail":"<≤4000`,
		`"reply":`,
		`"clear"`,
		"`unspecified`", "`flaw`", "`defend`",
		// the skill names each lens's next free id, since a lens cannot see its own closed numbers
		"`Next id`",
		// the key the re-check dispatch carries the author's reply in (SKILL.md)
		"`authorReply`",
		// a lens's test notes, always present; the author answers each line in the round it comes back (SKILL.md)
		`"testNotes":`,
		// what keeps a challenge open, and what narrows a lens from round 3
		`"severity":"<blocking|note>"`,
		"- Severity `blocking`: as written, the design would ship something wrong, unsafe, untestable or unbuildable, or would cost money, a limit or scope that no goal asks for. Anything else is a `note`.",
		"- From round 3, raise a new challenge only on a heading `Changed` names, or a `blocking` one anywhere.",
		"- From round 3, a missing test case for a behaviour the design states is a `testNotes` line, not a challenge, unless the gap makes the built thing wrong, unsafe or costly.",
	} {
		if !strings.Contains(contract, want) {
			t.Errorf("%s lacks %q", challengeFile, want)
		}
	}

	lines := strings.Split(contract, "\n")
	for _, want := range []string{
		// which claims a lens checks against the repo, and what a re-check shows it
		"- Check against the repo every claim about existing code, tables, endpoints or config under the headings you own, and every claim your challenge rests on. Cite file:line.",
		"- A re-check shows your `blocking` challenges, each with the author's reply in `authorReply`; the author closes notes. A reply closes a challenge only with evidence from the design or the repo; restating the choice does not.",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("%s lacks the whole line %q", challengeFile, want)
		}
	}

	// case-blind: the old contract spelled it in lower case, mid-line
	if old := "re-attack every section of your lens on each revision"; strings.Contains(strings.ToLower(contract), old) {
		t.Errorf("%s still holds %q", challengeFile, old)
	}
}

func TestGoBlock(t *testing.T) {
	_, rest, found := strings.Cut(readLens(t, "corduroy.md"), "\n## Go\n")
	if !found {
		t.Fatal("corduroy.md has no ## Go block")
	}
	block, _, _ := strings.Cut(rest, "\n## ")

	for _, want := range []string{"domain/", "api/", "pkg/http", "apierror", "app/", "main.go"} {
		if !strings.Contains(block, want) {
			t.Errorf("corduroy.md's Go block lacks %q", want)
		}
	}
}

func TestTypeScriptBlocks(t *testing.T) {
	const (
		heading = "## TypeScript"
		first   = "- Apply to `kit/` and to an app's `client/`, never to `basetobase/`."
	)

	for _, tc := range []struct {
		file  string
		lines int
	}{
		{"corduroy.md", 7},
		{"kt-22.md", 7},
		{"summit-six.md", 6},
	} {
		lines := strings.Split(readLens(t, tc.file), "\n")
		start := slices.Index(lines, heading)
		if start < 0 || slices.Contains(lines[start+1:], heading) {
			t.Errorf("%s does not have exactly one line %q", tc.file, heading)
			continue
		}
		if goBlock := slices.Index(lines, "## Go"); goBlock < 0 || goBlock > start {
			t.Errorf("%s's TypeScript block does not follow its ## Go block", tc.file)
		}

		block := nonEmptyLines(strings.Join(lines[start:], "\n"))
		if slices.ContainsFunc(block[1:], func(line string) bool { return strings.HasPrefix(line, "## ") }) {
			t.Errorf("%s has a heading after its TypeScript block", tc.file)
		}
		if len(block) != tc.lines {
			t.Errorf("%s's TypeScript block has %d non-empty lines, want %d", tc.file, len(block), tc.lines)
		}
		if len(block) < 2 || block[1] != first {
			t.Errorf("%s's TypeScript block does not start with %q", tc.file, first)
		}
	}
}

// fileLines reads a file of the repository, named from its root, as lines
func fileLines(t *testing.T, name string) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(repoRoot, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(data), "\n")
}

// section returns the lines under a heading, up to the next heading of its level or above.
// A line inside a code fence is never a heading.
func section(lines []string, heading string) ([]string, bool) {
	start := slices.Index(lines, heading)
	if start < 0 {
		return nil, false
	}
	level, _, _ := strings.Cut(heading, " ")
	rest := lines[start+1:]
	fenced := false
	for i, line := range rest {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		marks, _, found := strings.Cut(line, " ")
		if !fenced && found && marks != "" && strings.Trim(marks, "#") == "" && len(marks) <= len(level) {
			return rest[:i], true
		}
	}
	return rest, true
}

func TestAppClientStandard(t *testing.T) {
	const (
		practices = "docs/BEST_PRACTICES.md"
		guide     = "CLAUDE.md"
		kitGuide  = "kit/CLAUDE.md"
		flows     = "## The four golden flows"
		newScreen = "- **New screen:** a route in client/src/app/ over the kit's components and DataView → its queries through the kit's client → a jest test per state, and a Playwright flow when it writes. Never call fetch, style a screen or copy a kit file. See docs/BEST_PRACTICES.md §10."
	)

	clients, found := section(fileLines(t, practices), "## 10. App clients (TypeScript)")
	if !found {
		t.Fatalf("%s has no line %q", practices, "## 10. App clients (TypeScript)")
	}
	checklist, found := section(clients, "### The app checklist")
	if !found {
		t.Fatalf("%s's §10 has no line %q", practices, "### The app checklist")
	}
	var items []string
	for _, line := range checklist {
		if number, _, found := strings.Cut(line, ". "); found && number != "" && strings.Trim(number, "0123456789") == "" {
			items = append(items, number)
		}
	}
	if want := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}; !slices.Equal(items, want) {
		t.Errorf("%s's app checklist has the items %v, want %v", practices, items, want)
	}

	guideLines := fileLines(t, guide)
	for _, want := range []string{flows, newScreen} {
		if !slices.Contains(guideLines, want) {
			t.Errorf("%s lacks the line %q", guide, want)
		}
	}
	review, err := os.ReadFile(reviewPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"The four golden flows"`; !bytes.Contains(review, []byte(want)) {
		t.Errorf("%s does not hold %s", reviewPath, want)
	}
	for name, text := range map[string]string{guide: strings.Join(guideLines, "\n"), reviewPath: string(review)} {
		if strings.Contains(text, "three golden flows") {
			t.Errorf("%s still says %q", name, "three golden flows")
		}
	}

	rules, found := section(fileLines(t, kitGuide), "## Architecture rules")
	if !found {
		t.Fatalf("%s has no ## Architecture rules section", kitGuide)
	}
	for _, want := range []string{
		"- Every request of an app goes through the client `createClient` returns; no `fetch` and no other HTTP library.",
		"- No API data and no credential in any browser storage. On the phone, only the kit's keychain item and saved copy hold them.",
		"- No secret in an `EXPO_PUBLIC_` variable; `EXPO_PUBLIC_API_URL` is the only one.",
		"- Query hooks are imported from the kit, never from the query library.",
		"- A route file has no platform ending and no dot in its name; web-only code sits in a `.web` module outside `src/app/`.",
		"- A route's path and query carry opaque ids only.",
	} {
		if !slices.Contains(rules, want) {
			t.Errorf("%s's ## Architecture rules lacks the line %q", kitGuide, want)
		}
	}
	for _, name := range []string{"kit/src/client/CLAUDE.md", "kit/fixture/CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(repoRoot, name)); err != nil {
			t.Errorf("no %s: %v", name, err)
		}
	}
}

func TestHouseStyleLine(t *testing.T) {
	const (
		guide = "plugins/CLAUDE.md"
		style = "- House style binds every agent-read file (`rules.md`, `SKILL.md`, `precheck.md`, the lenses, `_challenge.md`): one imperative rule per line, with its reason in a short clause where the rule would look arbitrary without it. No preamble, hedging or politeness."
		old   = "rationale, hedging"
	)

	lines := fileLines(t, guide)
	if !slices.Contains(lines, style) {
		t.Errorf("%s lacks the line %q", guide, style)
	}
	for _, line := range lines {
		if strings.Contains(line, old) {
			t.Errorf("%s still says %q", guide, old)
		}
	}
}

func TestUIStandardBlock(t *testing.T) {
	lines := strings.Split(readLens(t, "bluebird.md"), "\n")
	start := slices.Index(lines, "## UI standard")
	if start < 0 {
		t.Fatal("bluebird.md has no ## UI standard block")
	}
	block := lines[start+1:]
	if slices.Contains(block, "## UI standard") {
		t.Error("bluebird.md has more than one ## UI standard block")
	}
	if len(block) < 2 {
		t.Fatalf("bluebird.md's UI standard block has %d lines, want at least 2", len(block))
	}
	startingWith := func(prefix string) string {
		i := slices.IndexFunc(block, func(line string) bool { return strings.HasPrefix(line, prefix) })
		if i < 0 {
			t.Errorf("bluebird.md's UI standard block has no line that starts %q", prefix)
			return ""
		}
		return block[i]
	}

	for _, tc := range []struct {
		name, text string
		wants      []string
	}{
		{"first line", block[0], []string{"@simplegoapp/kit", "proposes to build on it"}},
		{"second line", block[1], []string{"basetobase/", "app.Page", "email"}},
		{"text", strings.Join(block, "\n"), []string{"kit/UI_STANDARD.md", "UI_ADDENDUM.md", "src/ui/"}},
		{"built-from line", startingWith("- A screen built from"), []string{"Stack", "Slot", "Redirect", "header off", "ThemeProvider"}},
		{"line on counts", startingWith("- A `Select`"), []string{"FlatList", "scroll={false}"}},
	} {
		for _, want := range tc.wants {
			if !strings.Contains(tc.text, want) {
				t.Errorf("the %s of bluebird.md's UI standard block lacks %q", tc.name, want)
			}
		}
	}
}

var (
	pluginPath = regexp.MustCompile("\\$\\{CLAUDE_PLUGIN_ROOT\\}/([^\\s`]+)")
	codeSpan   = regexp.MustCompile("`([^`]+)`")
	quoted     = regexp.MustCompile(`"([^"]+)"`)
)

func TestSkillReferences(t *testing.T) {
	data, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatal(err)
	}
	front, body, found := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
	if !found || !strings.HasPrefix(string(data), "---\n") {
		t.Fatalf("%s has no frontmatter", skillPath)
	}

	fields := strings.Split(front, "\n")
	if !slices.Contains(fields, "name: system-design") {
		t.Errorf("%s frontmatter %q lacks name: system-design", skillPath, front)
	}
	if !slices.ContainsFunc(fields, func(field string) bool {
		return strings.HasPrefix(field, "description: Use after the what and why are agreed")
	}) {
		t.Errorf("%s description does not start %q", skillPath, "Use after the what and why are agreed")
	}

	lensIDs := []string{}
	for _, l := range lenses(t) {
		lensIDs = append(lensIDs, l.id)
	}

	// Lens subagents get these paths, so each must resolve inside the plugin; <id> stands for every lens
	paths := pluginPath.FindAllStringSubmatch(body, -1)
	if len(paths) == 0 {
		t.Errorf("%s names no ${CLAUDE_PLUGIN_ROOT} path", skillPath)
	}
	for _, match := range paths {
		resolved := []string{strings.TrimRight(match[1], ".,;:)")}
		if strings.Contains(resolved[0], "<id>") {
			pattern := resolved[0]
			resolved = nil
			for _, id := range lensIDs {
				resolved = append(resolved, strings.ReplaceAll(pattern, "<id>", id))
			}
		}
		for _, path := range resolved {
			if _, err := os.Stat(path); err != nil {
				t.Errorf("%s names %s: %v", skillPath, match[0], err)
			}
		}
	}

	for _, want := range []string{
		"${CLAUDE_PLUGIN_ROOT}/" + templatePath,
		"${CLAUDE_PLUGIN_ROOT}/" + precheckPath,
		"${CLAUDE_PLUGIN_ROOT}/" + lensDir + "/" + challengeFile,
		"${CLAUDE_PLUGIN_ROOT}/rules.md",
		// names the bypassed PR whose owed design this clears
		"`For: #<n>`",
		"`" + panelLine + "`",
		// the key the contract reads the author's reply from (_challenge.md)
		"`\"authorReply\"`",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("%s lacks %q", skillPath, want)
		}
	}

	template, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	headings := []string{"None"}
	for _, line := range strings.Split(string(template), "\n") {
		if heading, ok := strings.CutPrefix(line, "## "); ok {
			headings = append(headings, heading)
		}
	}

	lines := strings.Split(body, "\n")

	// A rule or prompt wrapped across lines hands a lens half of it, so each new line must be whole
	for _, text := range []string{
		"Checklist: `${CLAUDE_PLUGIN_ROOT}/skills/system-design/precheck.md`.",
		"Each heading of the template but \"Design review\" belongs to the one lens whose `Owns:` line names it.",
		"In a full design, write each element the design adds or changes in the template's element shape; in every design, write each **(designer's call)** as its decision line and follow its writing rules.",
		"Run the pre-check before the first sweep.",
		"Dispatch one Agent tool subagent per panel lens, all in one message, in parallel: `granite-chief` and `kt-22` on Opus, every other lens on Sonnet.",
		"Prompt each: `Sweep. Revision: <N>. Round: <n>. Lens: <lens path>. Contract: <contract path>. Design: <design path>. Changed: <headings>. Next id: <PREFIX>-<n>. Return only the JSON object.`",
		"`Round`: the number this sweep or re-check takes in the record.",
		"`Changed`: the headings changed since that lens last read the design; `all` on a design's first sweep and on every closing sweep; on a revision's first sweep, the headings the revision changes against the approved design.",
		"A return that lacks only `testNotes` is read with it empty.",
		"A point two lenses raised: answer it once, and end the second id's line the same way as the first.",
		"Answer each `note` in one line: revise, or close it `noted: <reason>`. Notes never hold quorum.",
		"At a closing sweep, close each note `noted: <reason>`; a revision made then owes another closing sweep.",
		"Answer each `testNotes` line: add the test to \"How we'll know it works\", or decline it with a reason.",
		"A `blocking` `unspecified`: never guess. Make it an owner question with your proposed answer and its reason.",
		"An `unspecified` `note`: settle it as a **(designer's call)** in \"Decisions\", or close it `noted: <reason>`.",
		"Count rounds since the record's last `Quorum:` line, or since the first sweep when there is none; closing sweeps count. From the 12th such round on, before answering each round, put its open `blocking` challenges to the owner in one batch.",
		"Dispatch one Agent tool subagent on Sonnet.",
		"Prompt it: `Pre-check. Checklist: <checklist path>. Template: <template path>. Design: <design path>. Changed: <headings>. Return only the JSON array.`",
		"`Changed`: the headings your answers, the owner's rulings and earlier fixes touched since the last dispatch; `all` before a first design's first sweep; before a revision's first sweep, the headings the revision changes against the approved design.",
		"Fix each finding, or leave it when the design already answers it.",
		"Dispatch it again once when its return is not one JSON array; after a second such return, run the round without it.",
		"It closes no challenge.",
		"Before each re-check, in order: write the round into the record, answer it, write the owner's rulings, run the pre-check and fix its findings, apply the revision rule, then dispatch.",
		"Add 1 to the revision when your answers, the owner's rulings or the pre-check's fixes changed any section but \"Design review\".",
		"Dispatch, all in one message, in parallel and on Sweep's models, each panel lens with a `blocking` challenge, still open or answered this round, that no owner ruling closed.",
		"Prompt each: `Re-check. Revision: <N>. Round: <n>. Lens: <lens path>. Contract: <contract path>. Design: <design path>. Changed: <headings>. Challenges: <JSON>. Next id: <PREFIX>-<n>. Return only the JSON object.`",
		"`<JSON>`: that lens's own `blocking` challenges from the round, each with an added `\"authorReply\"`, the author's reply: `revised <heading>`, your reply with its evidence, or `owner: <ruling>`.",
		"With no `blocking` challenge open, run a closing sweep: re-check every panel lens with `Changed: all` and `Challenges: []`.",
		"Quorum: every panel lens returns `clear` on the same revision in that closing sweep.",
		"Under `Round <n>:`, first write `Pre-check: <found> found, <fixed> fixed`, or `Pre-check: skipped`, for the pre-check that ran before that round.",
		"When a challenge closes, end its line with how: `: revised <heading>`, `: defended: <reason>`, `: owner: <ruling>`, `: noted: <reason>`, or `: withdrawn` when its lens dropped it with no revision, reply or ruling aimed at it.",
		"Under the round, write each answered test note as `Test note: <text>: added <test id>` or `Test note: <text>: declined: <reason>`.",
		"Run the pre-check before the revision's first sweep.",
		"Answer every `blocking` challenge. Never close one yourself: only its lens or an owner ruling closes it.",
		"A `blocking` challenge its lens keeps open after two answers: make it an owner question.",
		"Two lenses asking the same question, or opposite changes to the same text: one owner question naming both ids.",
		"Write each ruling into \"Decisions\" marked **(owner)**; it closes every id it answers.",
		"Read each return: a challenge left out by its own lens is closed, one kept open carries the lens's `reply`, and a new id is a new challenge.",
		"Before each answer, write the round just returned into the record.",
		"Each sweep, re-check and closing sweep is the next round.",
	} {
		if !slices.Contains(lines, "- "+text) {
			t.Errorf("%s lacks the whole line %q", skillPath, "- "+text)
		}
	}
	if slices.ContainsFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, "- `unspecified`: never guess")
	}) {
		t.Errorf("%s keeps the line that sends every `unspecified` to the owner", skillPath)
	}
	if strings.Contains(body, "Add 1 to the revision when your answers changed any section") {
		t.Errorf("%s keeps the revision rule that ignores the owner's rulings and the pre-check's fixes", skillPath)
	}
	// Sweep's dispatch line is the one place the models are named; Re-check points back to it
	if n := strings.Count(body, "on Opus"); n != 1 {
		t.Errorf("%s says %q %d times, want 1 (Sweep)", skillPath, "on Opus", n)
	}
	for _, gone := range []string{"open challenges or not", "Test notes: <JSON>", "Test notes for the plan"} {
		if strings.Contains(body, gone) {
			t.Errorf("%s still says %q", skillPath, gone)
		}
	}
	owner, pre, recheck := slices.Index(lines, "## Owner questions"), slices.Index(lines, "## Pre-check"), slices.Index(lines, "## Re-check")
	if owner < 0 || pre < 0 || recheck < 0 || owner >= pre || pre >= recheck {
		t.Errorf("%s sections Owner questions, Pre-check, Re-check sit at %d, %d, %d, want all found in that order", skillPath, owner, pre, recheck)
	}

	// Lens subagents are stateless, so the sweep and the re-check each name the next free challenge id
	prompts := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "- Prompt each:") {
			prompts++
			for _, want := range []string{"Next id: <PREFIX>-<n>.", "Round: <n>.", "Changed: <headings>."} {
				if !strings.Contains(line, want) {
					t.Errorf("%s prompt %q lacks %q", skillPath, line, want)
				}
			}
		}
	}
	if prompts != 2 {
		t.Errorf("%s has %d dispatch prompts, want the sweep's and the re-check's", skillPath, prompts)
	}

	// The panel lines name lenses by role id and sections by heading, so a typo leaves a lens off the panel
	for _, rule := range []struct {
		label string
		want  []string
	}{
		{"- Full panel:", []string{"every lens", "`magic-carpet`", "`bluebird`", "screen"}},
		{"- Short panel:", []string{"`granite-chief`", `"None"`}},
		{"- A lens's section:", []string{"`corduroy`", "`summit-six`", "`gold-coast`", "`kt-22`", "`mainline`"}},
		{"- Every panel:", []string{"`builder`"}},
	} {
		i := slices.IndexFunc(lines, func(line string) bool {
			return strings.HasPrefix(line, rule.label)
		})
		if i < 0 {
			t.Errorf("%s lacks a line starting %q", skillPath, rule.label)
			continue
		}
		for _, want := range rule.want {
			if !strings.Contains(lines[i], want) {
				t.Errorf("%s line %q lacks %q", skillPath, lines[i], want)
			}
		}
		for _, span := range codeSpan.FindAllStringSubmatch(lines[i], -1) {
			if !slices.Contains(lensIDs, span[1]) {
				t.Errorf("%s line %q names %q, which is no lens", skillPath, lines[i], span[1])
			}
		}
		for _, quote := range quoted.FindAllStringSubmatch(lines[i], -1) {
			if !slices.Contains(headings, quote[1]) {
				t.Errorf("%s line %q names %q, which is no template heading", skillPath, lines[i], quote[1])
			}
		}
	}
}

// versionAbove reports whether version is above floor, both MAJOR.MINOR.PATCH, compared part by part as numbers
func versionAbove(version, floor string) (bool, error) {
	parse := func(v string) ([]int, error) {
		parts := strings.Split(v, ".")
		if len(parts) != 3 {
			return nil, fmt.Errorf("version %q has %d parts, want 3", v, len(parts))
		}
		nums := make([]int, len(parts))
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("version %q: %w", v, err)
			}
			nums[i] = n
		}
		return nums, nil
	}

	v, err := parse(version)
	if err != nil {
		return false, err
	}
	f, err := parse(floor)
	if err != nil {
		return false, err
	}
	return slices.Compare(v, f) > 0, nil
}

var elementHead = regexp.MustCompile(`^\*\*.+\*\* \(in .+\)$`)

func TestPrecheck(t *testing.T) {
	data, err := os.ReadFile(precheckPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)

	if n := len(nonEmptyLines(text)); n > maxLensLines {
		t.Errorf("%s has %d non-empty lines, the cap is %d", precheckPath, n, maxLensLines)
	}

	// The output keys P1 and the loop read back
	for _, want := range []string{`"section":`, `"quote":`, `"rule":`, `"fix":`} {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q", precheckPath, want)
		}
	}

	lines := strings.Split(text, "\n")
	for _, want := range []string{
		"- With `Changed` not `all`, check element fields, decision lines, numbers, citations and test ids only in the sections it names.",
		"- Check stale text and facts stated twice across the whole design, against the sections `Changed` names.",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("%s lacks the line %q", precheckPath, want)
		}
	}

	var findings []string
	for _, line := range lines {
		if strings.HasSuffix(line, findingSuffix) {
			findings = append(findings, strings.TrimPrefix(line, "- "))
		}
	}
	if len(findings) != 9 {
		t.Errorf("%s has %d finding lines, want 9", precheckPath, len(findings))
	}

	raw, err := os.ReadFile(filepath.Join(fixtureDir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected []struct {
		Rule    string `json:"rule"`
		Section string `json:"section"`
		Quote   string `json:"quote"`
	}
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatalf("expected.json: %v", err)
	}

	seeded, err := os.ReadFile(filepath.Join(fixtureDir, "seeded.md"))
	if err != nil {
		t.Fatal(err)
	}
	var headings []string
	for _, line := range strings.Split(string(seeded), "\n") {
		if heading, ok := strings.CutPrefix(line, "## "); ok {
			headings = append(headings, heading)
		}
	}

	// Each seeded gap is one finding line, so P1 can match a run's output to the fixture by rule and section
	for _, finding := range findings {
		n := 0
		for _, entry := range expected {
			if entry.Rule == finding {
				n++
			}
		}
		if n != 1 {
			t.Errorf("finding line %q is the rule of %d expected.json entries, want 1", finding, n)
		}
	}
	for _, entry := range expected {
		if !slices.Contains(findings, entry.Rule) {
			t.Errorf("expected.json rule %q is no finding line of %s", entry.Rule, precheckPath)
		}
		if !slices.Contains(headings, entry.Section) {
			t.Errorf("expected.json section %q is no heading of seeded.md", entry.Section)
		}
		if entry.Quote == "" {
			t.Errorf("expected.json entry for %q has an empty quote", entry.Rule)
		}
	}

	clean, err := os.ReadFile(filepath.Join(fixtureDir, "clean.md"))
	if err != nil {
		t.Fatal(err)
	}
	var elements [][]string
	var current []string
	for _, line := range strings.Split(string(clean), "\n") {
		switch {
		case elementHead.MatchString(line):
			current = []string{line}
		case current != nil && strings.TrimSpace(line) == "":
			elements = append(elements, current)
			current = nil
		case current != nil:
			current = append(current, line)
		}
	}
	if current != nil {
		elements = append(elements, current)
	}
	if len(elements) == 0 {
		t.Error("clean.md has no element")
	}
	fields := []string{"- Is:", "- Inputs:", "- Does:", "- Fails:", "- Bounds:", "- Applies:", "- Tests:", "- Sources:"}
	for _, element := range elements {
		at := 0
		for _, field := range fields {
			i := slices.IndexFunc(element[at:], func(line string) bool {
				return strings.HasPrefix(line, field)
			})
			if i < 0 {
				t.Errorf("clean.md element %q lacks %q after its line %d", element[0], field, at)
				continue
			}
			at += i + 1
		}
	}

	for _, tc := range []struct {
		version, floor string
		want, err      bool
	}{
		{"0.4.0", "0.1.0", true, false},
		{"0.10.0", "0.9.0", true, false},
		{"0.1.0", "0.1.0", false, false},
		{"0.0.9", "0.1.0", false, false},
		{"1.0.0", "0.9.9", true, false},
		{"0.x.0", "0.1.0", false, true},
		{"0.4", "0.1.0", false, true},
		{"", "0.1.0", false, true},
	} {
		got, err := versionAbove(tc.version, tc.floor)
		if (err != nil) != tc.err {
			t.Errorf("versionAbove(%q, %q) error = %v, want error %t", tc.version, tc.floor, err, tc.err)
			continue
		}
		if got != tc.want {
			t.Errorf("versionAbove(%q, %q) = %t, want %t", tc.version, tc.floor, got, tc.want)
		}
	}

	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatalf("%s: %v", manifestPath, err)
	}
	if above, err := versionAbove(manifest.Version, versionFloor); err != nil || !above {
		t.Errorf("%s version %q above %q = %t, %v; want true, no error", manifestPath, manifest.Version, versionFloor, above, err)
	}
}

// evalCase is one recorded design the panel eval sweeps, with the defects known in it
type evalCase struct {
	ID     string      `json:"id"`
	Design string      `json:"design"`
	Commit string      `json:"commit"`
	Lenses []string    `json:"lenses"`
	Split  string      `json:"split"`
	Known  []evalPoint `json:"known"`
}

// evalPoint is one known defect and the challenge ids that name it
type evalPoint struct {
	Point string   `json:"point"`
	IDs   []string `json:"ids"`
}

var (
	commitHash  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	challengeID = regexp.MustCompile(`^([A-Z]+)-[0-9]+$`)
)

// decodeStrict refuses unknown keys and anything after the first JSON value
func decodeStrict(data []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return err
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return fmt.Errorf("data follows the first JSON value")
	}
	return nil
}

// caseFaults returns one message per broken rule; name is the file name without .json
func caseFaults(c evalCase, name string, roster []lens) []string {
	var faults []string

	if c.ID != name {
		faults = append(faults, fmt.Sprintf("id %q is not the file name %q", c.ID, name))
	}
	if !commitHash.MatchString(c.Commit) {
		faults = append(faults, fmt.Sprintf("commit %q is not 40 lower-case hex digits", c.Commit))
	}
	if !strings.HasPrefix(c.Design, specsDir) || !strings.HasSuffix(c.Design, ".md") || c.Design != path.Clean(c.Design) {
		faults = append(faults, fmt.Sprintf("design %q is not a clean .md path under %s", c.Design, specsDir))
	} else if info, err := os.Stat(filepath.Join(repoRoot, c.Design)); err != nil || !info.Mode().IsRegular() {
		faults = append(faults, fmt.Sprintf("design %q is not a file on this branch", c.Design))
	}

	byID := map[string]string{}
	for _, l := range roster {
		byID[l.id] = l.prefix
	}
	prefixes := map[string]bool{}
	var lensFault string
	seen := map[string]bool{}
	for _, id := range c.Lenses {
		prefix, ok := byID[id]
		switch {
		case !ok:
			lensFault = fmt.Sprintf("lenses names %q, which is no role id", id)
		case seen[id]:
			lensFault = fmt.Sprintf("lenses names %q twice", id)
		}
		seen[id] = true
		prefixes[prefix] = true
	}
	if len(c.Lenses) == 0 {
		lensFault = "lenses is empty"
	}
	if lensFault != "" {
		faults = append(faults, lensFault)
	}

	if c.Split != "train" && c.Split != "holdout" {
		faults = append(faults, fmt.Sprintf("split %q is not train or holdout", c.Split))
	}
	if c.Known == nil {
		faults = append(faults, "known is null; a healthy case holds []")
	}

	var pointFault, idsFault string
	for _, k := range c.Known {
		if n := utf8.RuneCountInString(k.Point); n < 1 || n > maxPointChars {
			pointFault = fmt.Sprintf("point %q has %d characters, want 1 to %d", k.Point, n, maxPointChars)
		}
		if len(k.IDs) == 0 {
			idsFault = fmt.Sprintf("ids: point %q has none", k.Point)
		}
		for _, id := range k.IDs {
			m := challengeID.FindStringSubmatch(id)
			switch {
			case m == nil:
				idsFault = fmt.Sprintf("ids: %q is not PREFIX-number", id)
			case !prefixes[m[1]]:
				idsFault = fmt.Sprintf("ids: %q has a prefix of no lens in this case", id)
			}
		}
	}
	if pointFault != "" {
		faults = append(faults, pointFault)
	}
	if idsFault != "" {
		faults = append(faults, idsFault)
	}
	return faults
}

// readCases returns every cases/*.json in name order, decoded strictly
func readCases(t *testing.T) []evalCase {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(evalDir, "cases", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("%s/cases has no case file", evalDir)
	}
	slices.Sort(files)

	var cases []evalCase
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var c evalCase
		if err := decodeStrict(data, &c); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		cases = append(cases, c)
	}
	return cases
}

func TestPanelEvalCases(t *testing.T) {
	t.Run("faults", func(t *testing.T) {
		const design = "docs/superpowers/specs/2026-12-01-design-shapes-design.md"
		sound := func() (evalCase, string) {
			return evalCase{
				ID:     "x-r1",
				Design: design,
				Commit: strings.Repeat("a", 40),
				Lenses: []string{"builder", "mainline"},
				Split:  "train",
				Known:  []evalPoint{{Point: "a defect", IDs: []string{"BLD-1", "FUN-2"}}},
			}, "x-r1"
		}

		tests := []struct {
			name   string
			change func(c *evalCase, name *string)
			want   string
		}{
			{"sound", func(c *evalCase, name *string) {}, ""},
			{"healthy", func(c *evalCase, name *string) { c.Known = []evalPoint{} }, ""},
			{"id", func(c *evalCase, name *string) { *name = "y-r1" }, "id"},
			{"short commit", func(c *evalCase, name *string) { c.Commit = "34d7ef2" }, "commit"},
			{"upper-case commit", func(c *evalCase, name *string) { c.Commit = strings.Repeat("a", 39) + "A" }, "commit"},
			{"outside specs", func(c *evalCase, name *string) { c.Design = "docs/superpowers/plans/x.md" }, "design"},
			{"climbing path", func(c *evalCase, name *string) { c.Design = "docs/superpowers/specs/../plans/x.md" }, "design"},
			{"missing design", func(c *evalCase, name *string) { c.Design = "docs/superpowers/specs/no-such-design.md" }, "design"},
			{"prefix for a lens", func(c *evalCase, name *string) { c.Lenses, c.Known = []string{"GOAL"}, []evalPoint{} }, "lenses"},
			{"groomer", func(c *evalCase, name *string) { c.Lenses, c.Known = []string{"groomer"}, []evalPoint{} }, "lenses"},
			{"repeated lens", func(c *evalCase, name *string) { c.Lenses = []string{"builder", "mainline", "builder"} }, "lenses"},
			{"no lens", func(c *evalCase, name *string) { c.Lenses, c.Known = []string{}, []evalPoint{} }, "lenses"},
			{"split", func(c *evalCase, name *string) { c.Split = "test" }, "split"},
			{"null known", func(c *evalCase, name *string) { c.Known = nil }, "known"},
			{"long point", func(c *evalCase, name *string) {
				c.Known = []evalPoint{{Point: strings.Repeat("é", maxPointChars+1), IDs: []string{"BLD-1"}}}
			}, "point"},
			{"empty point", func(c *evalCase, name *string) {
				c.Known = []evalPoint{{Point: "", IDs: []string{"BLD-1"}}}
			}, "point"},
			{"point with no id", func(c *evalCase, name *string) {
				c.Known = []evalPoint{{Point: "a defect", IDs: []string{}}}
			}, "ids"},
			{"id of an absent lens", func(c *evalCase, name *string) {
				c.Known = []evalPoint{{Point: "a defect", IDs: []string{"SEC-1"}}}
			}, "ids"},
			{"malformed id", func(c *evalCase, name *string) {
				c.Known = []evalPoint{{Point: "a defect", IDs: []string{"BLD1"}}}
			}, "ids"},
		}

		roster := lenses(t)
		for _, tt := range tests {
			c, name := sound()
			tt.change(&c, &name)
			got := caseFaults(c, name, roster)
			switch {
			case tt.want == "" && len(got) != 0:
				t.Errorf("%s: faults %q, want none", tt.name, got)
			case tt.want != "" && (len(got) != 1 || !strings.Contains(got[0], tt.want)):
				t.Errorf("%s: faults %q, want exactly one containing %q", tt.name, got, tt.want)
			}
		}
	})

	t.Run("committed", func(t *testing.T) {
		for _, bad := range []string{`{"id":"a","splits":"train"}`, `{"id":"a"} {"id":"b"}`, `{"id":"a"}}`, `{"id":"a"}]`} {
			var c evalCase
			if err := decodeStrict([]byte(bad), &c); err == nil {
				t.Errorf("decodeStrict accepted %q", bad)
			}
		}

		files, err := filepath.Glob(filepath.Join(evalDir, "cases", "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(files)
		cases := readCases(t)
		roster := lenses(t)

		ids := map[string]bool{}
		withKnown := map[string]int{}
		healthy := map[string]int{}
		holdoutPoints := 0
		for i, c := range cases {
			name := strings.TrimSuffix(filepath.Base(files[i]), ".json")
			for _, fault := range caseFaults(c, name, roster) {
				t.Errorf("%s: %s", filepath.Base(files[i]), fault)
			}
			if ids[c.ID] {
				t.Errorf("id %q is used by two cases", c.ID)
			}
			ids[c.ID] = true
			if len(c.Known) == 0 {
				healthy[c.Split]++
			} else {
				withKnown[c.Split]++
			}
			if c.Split == "holdout" {
				holdoutPoints += len(c.Known)
			}
		}
		for _, split := range []string{"train", "holdout"} {
			if healthy[split] == 0 {
				t.Errorf("split %q has no healthy case", split)
			}
			if withKnown[split] == 0 {
				t.Errorf("split %q has no case with known points", split)
			}
		}
		if holdoutPoints < minHoldoutPoints {
			t.Errorf("holdout cases hold %d known points, want at least %d", holdoutPoints, minHoldoutPoints)
		}
	})
}

const (
	evalRuns              = 2
	recallTolerance       = 0.125
	noiseTolerance        = 0.5
	tokenTolerancePercent = 10
	duplicateTolerance    = 7.0
)

// evalRun is the scores of one run of the panel over every case
type evalRun struct {
	RecallTrain   float64 `json:"recallTrain"`
	RecallHoldout float64 `json:"recallHoldout"`
	Noise         float64 `json:"noise"`
	Duplicates    int     `json:"duplicates"`
	Tokens        int     `json:"tokens"`
	Dispatches    int     `json:"dispatches"`
	Blocking      int     `json:"blocking"`
	Notes         int     `json:"notes"`
}

// evalSide is the runs of one copy of the panel
type evalSide struct {
	Commit string    `json:"commit"`
	Runs   []evalRun `json:"runs"`
}

// evalResult is result.json: the hashes of the text the panel ran on and both sides' runs
type evalResult struct {
	Hashes struct {
		Contract string `json:"contract"`
		Sweep    string `json:"sweep"`
	} `json:"hashes"`
	Before evalSide `json:"before"`
	After  evalSide `json:"after"`
}

// sweepSection returns the lines from the first line that is exactly "## Sweep"
// up to, excluding, the next line starting "## "
func sweepSection(skill string) (string, error) {
	var section strings.Builder
	found := false
	for _, line := range strings.SplitAfter(skill, "\n") {
		bare := strings.TrimSuffix(line, "\n")
		switch {
		case !found && bare == "## Sweep":
			found = true
		case found && strings.HasPrefix(bare, "## "):
			return section.String(), nil
		case !found:
			continue
		}
		section.WriteString(line)
	}
	if !found {
		return "", fmt.Errorf("no line is exactly %q", "## Sweep")
	}
	return section.String(), nil
}

// evalHashes returns the SHA-256 of the contract file and of the skill's Sweep section, as on disk
func evalHashes() (contract, sweep string, err error) {
	contractText, err := os.ReadFile(filepath.Join(lensDir, challengeFile))
	if err != nil {
		return "", "", err
	}
	skill, err := os.ReadFile(skillPath)
	if err != nil {
		return "", "", err
	}
	section, err := sweepSection(string(skill))
	if err != nil {
		return "", "", fmt.Errorf("%s: %w", skillPath, err)
	}
	c := sha256.Sum256(contractText)
	s := sha256.Sum256([]byte(section))
	return hex.EncodeToString(c[:]), hex.EncodeToString(s[:]), nil
}

// evalGate returns one message per way the result fails; none means it passes
func evalGate(result evalResult, contract, sweep string) []string {
	var faults []string
	for _, side := range []struct {
		name string
		side evalSide
	}{{"before", result.Before}, {"after", result.After}} {
		if !commitHash.MatchString(side.side.Commit) {
			faults = append(faults, fmt.Sprintf("%s commit %q is not 40 lower-case hex digits", side.name, side.side.Commit))
		}
		if len(side.side.Runs) != evalRuns {
			faults = append(faults, fmt.Sprintf("%s has %d runs, want %d", side.name, len(side.side.Runs), evalRuns))
		}
		for i, r := range side.side.Runs {
			at := fmt.Sprintf("%s run %d", side.name, i+1)
			for _, key := range []struct {
				name string
				v    float64
			}{{"recallTrain", r.RecallTrain}, {"recallHoldout", r.RecallHoldout}} {
				if key.v < 0 || key.v > 1 {
					faults = append(faults, fmt.Sprintf("%s %s %v is outside 0 to 1", at, key.name, key.v))
				}
			}
			for _, key := range []struct {
				name string
				v    float64
			}{{"noise", r.Noise}, {"duplicates", float64(r.Duplicates)}, {"blocking", float64(r.Blocking)}, {"notes", float64(r.Notes)}} {
				if key.v < 0 {
					faults = append(faults, fmt.Sprintf("%s %s %v is negative", at, key.name, key.v))
				}
			}
			if r.Tokens < 1 {
				faults = append(faults, fmt.Sprintf("%s tokens %d is below 1", at, r.Tokens))
			}
			if r.Dispatches < 1 {
				faults = append(faults, fmt.Sprintf("%s dispatches %d is below 1", at, r.Dispatches))
			}
		}
	}
	if len(faults) != 0 {
		return faults
	}

	if result.Hashes.Contract != contract || result.Hashes.Sweep != sweep {
		return []string{fmt.Sprintf(`hashes differ: want {"contract":%q,"sweep":%q}`, contract, sweep)}
	}

	lowest := func(runs []evalRun, key func(evalRun) float64) float64 {
		return min(key(runs[0]), key(runs[1]))
	}
	highest := func(runs []evalRun, key func(evalRun) float64) float64 {
		return max(key(runs[0]), key(runs[1]))
	}
	mean := func(runs []evalRun) float64 {
		return float64(runs[0].Duplicates+runs[1].Duplicates) / 2
	}
	before, after := result.Before.Runs, result.After.Runs

	holdout := func(r evalRun) float64 { return r.RecallHoldout }
	if b, a := lowest(before, holdout), lowest(after, holdout); a < b-recallTolerance {
		faults = append(faults, fmt.Sprintf("recallHoldout fell: after's lower run %v is below before's lower run %v by more than %v", a, b, recallTolerance))
	}
	noise := func(r evalRun) float64 { return r.Noise }
	if b, a := highest(before, noise), highest(after, noise); a > b+noiseTolerance {
		faults = append(faults, fmt.Sprintf("noise rose: after's higher run %v is above before's higher run %v by more than %v", a, b, noiseTolerance))
	}
	beforeTokens := max(before[0].Tokens, before[1].Tokens)
	afterTokens := max(after[0].Tokens, after[1].Tokens)
	if afterTokens*100 > beforeTokens*(100+tokenTolerancePercent) {
		faults = append(faults, fmt.Sprintf("tokens rose: after's higher run %d is above before's higher run %d by more than %d%%", afterTokens, beforeTokens, tokenTolerancePercent))
	}
	if b, a := mean(before), mean(after); a > b+duplicateTolerance {
		faults = append(faults, fmt.Sprintf("duplicates rose: after's mean %v is above before's mean %v by more than %v", a, b, duplicateTolerance))
	}
	return faults
}

func TestPanelEvalResult(t *testing.T) {
	t.Run("sweep section", func(t *testing.T) {
		tests := []struct {
			name, skill, want string
			wantErr           bool
		}{
			{"middle section", "# T\n\n## Sweep\n- a\n\n## Answer\n- b\n", "## Sweep\n- a\n\n", false},
			{"last section", "## Sweep\n- a\n", "## Sweep\n- a\n", false},
			{"no final newline", "## Sweep\n- a", "## Sweep\n- a", false},
			{"subheading stays", "## Sweep\n### Sub\n- a\n## B\n", "## Sweep\n### Sub\n- a\n", false},
			{"longer heading", "## Sweeping\n- a\n", "", true},
			{"no sweep", "## Answer\n- b\n", "", true},
		}
		for _, tt := range tests {
			got, err := sweepSection(tt.skill)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("%s: sweepSection(%q) = %q, %v; want %q, error %t", tt.name, tt.skill, got, err, tt.want, tt.wantErr)
			}
		}
	})

	t.Run("gate", func(t *testing.T) {
		run := evalRun{RecallTrain: 1, RecallHoldout: 0.875, Noise: 2, Duplicates: 2, Tokens: 1_000_000, Dispatches: 38, Blocking: 40}
		pair := func(a, b float64, set func(*evalRun, float64)) []evalRun {
			x, y := run, run
			set(&x, a)
			set(&y, b)
			return []evalRun{x, y}
		}
		holdout := func(a, b float64) []evalRun {
			return pair(a, b, func(r *evalRun, v float64) { r.RecallHoldout = v })
		}
		noise := func(a, b float64) []evalRun {
			return pair(a, b, func(r *evalRun, v float64) { r.Noise = v })
		}
		tokens := func(a, b int) []evalRun {
			return pair(float64(a), float64(b), func(r *evalRun, v float64) { r.Tokens = int(v) })
		}
		duplicates := func(a, b int) []evalRun {
			return pair(float64(a), float64(b), func(r *evalRun, v float64) { r.Duplicates = int(v) })
		}
		dispatches := func(a, b int) []evalRun {
			return pair(float64(a), float64(b), func(r *evalRun, v float64) { r.Dispatches = int(v) })
		}
		tests := []struct {
			name   string
			change func(*evalResult)
			want   string
		}{
			{"identical", func(r *evalResult) {}, ""},
			{"recall inside", func(r *evalResult) { r.After.Runs = holdout(0.75, 1) }, ""},
			{"recall outside", func(r *evalResult) { r.After.Runs = holdout(0.625, 1) }, "recallHoldout"},
			{"recall, before's lower run", func(r *evalResult) {
				r.Before.Runs = holdout(0.875, 0.5)
				r.After.Runs = holdout(0.375, 0.375)
			}, ""},
			{"recall, after's second run", func(r *evalResult) { r.After.Runs = holdout(1, 0.625) }, "recallHoldout"},
			{"noise inside", func(r *evalResult) { r.After.Runs = noise(2.5, 1) }, ""},
			{"noise outside", func(r *evalResult) { r.After.Runs = noise(2.75, 1) }, "noise"},
			{"noise, after's second run", func(r *evalResult) { r.After.Runs = noise(1, 2.75) }, "noise"},
			{"noise, before's higher run", func(r *evalResult) {
				r.Before.Runs = noise(2, 3)
				r.After.Runs = noise(3.5, 3.5)
			}, ""},
			{"tokens inside", func(r *evalResult) { r.After.Runs = tokens(1_100_000, 900_000) }, ""},
			{"tokens outside", func(r *evalResult) { r.After.Runs = tokens(1_100_001, 900_000) }, "tokens"},
			{"tokens, after's second run", func(r *evalResult) { r.After.Runs = tokens(900_000, 1_100_001) }, "tokens"},
			{"tokens, before's higher run", func(r *evalResult) {
				r.Before.Runs = tokens(1_000_000, 2_000_000)
				r.After.Runs = tokens(2_200_000, 2_200_000)
			}, ""},
			{"duplicates, before's mean", func(r *evalResult) {
				r.Before.Runs = duplicates(0, 4)
				r.After.Runs = duplicates(9, 9)
			}, ""},
			{"duplicates, before's mean, outside", func(r *evalResult) {
				r.Before.Runs = duplicates(0, 4)
				r.After.Runs = duplicates(10, 9)
			}, "duplicates"},
			{"no tokens", func(r *evalResult) { r.After.Runs = tokens(0, 1_000_000) }, "tokens"},
			{"duplicates inside", func(r *evalResult) { r.After.Runs = duplicates(9, 9) }, ""},
			{"duplicates inside, uneven", func(r *evalResult) { r.After.Runs = duplicates(10, 8) }, ""},
			{"duplicates outside", func(r *evalResult) { r.After.Runs = duplicates(10, 9) }, "duplicates"},
			{"better everywhere", func(r *evalResult) {
				for i := range r.After.Runs {
					r.After.Runs[i].RecallHoldout = 1
					r.After.Runs[i].Noise = 0
					r.After.Runs[i].Tokens = 1
					r.After.Runs[i].Duplicates = 0
				}
			}, ""},
			{"contract hash", func(r *evalResult) { r.Hashes.Contract = "x" }, `hashes differ: want {"contract":"c","sweep":"s"}`},
			{"sweep hash", func(r *evalResult) { r.Hashes.Sweep = "x" }, "hashes differ"},
			{"one run", func(r *evalResult) { r.After.Runs = r.After.Runs[:1] }, "runs"},
			{"no runs", func(r *evalResult) { r.Before.Runs = nil }, "runs"},
			{"three runs", func(r *evalResult) { r.After.Runs = append(r.After.Runs, run) }, "runs"},
			{"short commit", func(r *evalResult) { r.After.Commit = "34d7ef2" }, "commit"},
			{"recall above 1", func(r *evalResult) { r.After.Runs = holdout(1.5, 1) }, "recallHoldout"},
			{"negative tokens", func(r *evalResult) { r.After.Runs = tokens(-1, 1) }, "tokens"},
			{"no dispatch", func(r *evalResult) { r.After.Runs = dispatches(0, 38) }, "dispatches"},
		}
		for _, tt := range tests {
			result := evalResult{
				Before: evalSide{Commit: strings.Repeat("a", 40), Runs: []evalRun{run, run}},
				After:  evalSide{Commit: strings.Repeat("b", 40), Runs: []evalRun{run, run}},
			}
			result.Hashes.Contract, result.Hashes.Sweep = "c", "s"
			tt.change(&result)
			got := evalGate(result, "c", "s")
			switch {
			case tt.want == "" && len(got) != 0:
				t.Errorf("%s: faults %q, want none", tt.name, got)
			case tt.want != "" && (len(got) != 1 || !strings.Contains(got[0], tt.want)):
				t.Errorf("%s: faults %q, want exactly one containing %q", tt.name, got, tt.want)
			}
		}
	})

	t.Run("committed result", func(t *testing.T) {
		contract, sweep, err := evalHashes()
		if err != nil {
			t.Fatalf("evalHashes: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(evalDir, "result.json"))
		if err != nil {
			t.Fatalf("%v\nhashes: want {\"contract\":%q,\"sweep\":%q}", err, contract, sweep)
		}
		var result evalResult
		if err := decodeStrict(data, &result); err != nil {
			t.Fatalf("result.json: %v", err)
		}
		for _, fault := range evalGate(result, contract, sweep) {
			t.Error(fault)
		}
		want := 0
		for _, c := range readCases(t) {
			want += len(c.Lenses)
		}
		for side, s := range map[string]evalSide{"before": result.Before, "after": result.After} {
			for i, r := range s.Runs {
				if r.Dispatches < want {
					t.Errorf("%s run %d: dispatches %d, want at least %d", side, i+1, r.Dispatches, want)
				}
			}
		}
	})
}
