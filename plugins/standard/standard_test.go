package standard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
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
	versionFloor  = "0.1.0"
	// Granite Chief's patrol template reads the panel's prefixes up to ". Why:"
	panelLine = "Panel: <prefixes>. Why: <reason>"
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
	} {
		if !strings.Contains(rules, want) {
			t.Errorf("rules.md lacks %q", want)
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

func TestTemplateSections(t *testing.T) {
	data, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}

	var header, headings []string
	for _, line := range strings.Split(string(data), "\n") {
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
	if !slices.Contains(strings.Split(string(data), "\n"), panelLine) {
		t.Errorf("template lacks the line %q", panelLine)
	}
	if countLine := "Pre-check: <found> found, <fixed> fixed"; !slices.Contains(strings.Split(string(data), "\n"), countLine) {
		t.Errorf("template lacks the line %q", countLine)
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
		// a lens's test notes, always present (SKILL.md carries them to the design PR)
		`"testNotes":`,
		// rounds 1 and 2 attack everything; from round 3 the triage lines narrow a lens
		"- In rounds 1 and 2, re-attack every section of your lens on each revision: a fix for one lens can break another.",
		"- From round 3, raise a new challenge only on a section `Changed` names, or on something that would make the built thing wrong, unsafe or costly; with `Changed: all`, on any section.",
		"- From round 3, keep or close each open challenge on the author's reply, as before.",
		"- From round 3, a missing test case for a behaviour the design states is a `testNotes` line, not a challenge, unless the gap would make the built thing wrong, unsafe or costly; keep each line of `Test notes` that is still missing.",
		"- From round 3, these lines take precedence over your lens's own.",
	} {
		if !strings.Contains(contract, want) {
			t.Errorf("%s lacks %q", challengeFile, want)
		}
	}

	if old := "- Re-attack every section of your lens on each revision"; strings.Contains(contract, old) {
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
		"In a full design, write each element the design adds or changes in the template's element shape; in every design, write each **(designer's call)** as its decision line and follow its writing rules.",
		"Run the pre-check before the first sweep.",
		"Dispatch `granite-chief` and `kt-22` on Opus, and every other lens on Sonnet.",
		"Prompt each: `Sweep. Revision: <N>. Round: <n>. Lens: <lens path>. Contract: <contract path>. Design: <design path>. Changed: <headings>. Next id: <PREFIX>-<n>. Return only the JSON object.`",
		"`Round`: the number this sweep or re-check takes in the record.",
		"`Changed` for a lens: as for the pre-check, the pre-check's own fixes included.",
		"A return that lacks only `testNotes` is read with it empty, not dispatched again.",
		"Dispatch one Agent tool subagent on Sonnet.",
		"Prompt it: `Pre-check. Checklist: <checklist path>. Template: <template path>. Design: <design path>. Changed: <headings>. Return only the JSON array.`",
		"`Changed`: the headings your answers, the owner's rulings and earlier fixes touched since the last dispatch; `all` before a first design's first sweep; before a revision's first sweep, the headings the revision changes against the approved design.",
		"Fix each finding, or leave it when the design already answers it.",
		"Dispatch it again once when its return is not one JSON array; after a second such return, run the round without it.",
		"It closes no challenge.",
		"Before each re-check, in order: write the round into the record, answer it, write the owner's rulings, run the pre-check and fix its findings, apply the revision rule, then dispatch.",
		"Add 1 to the revision when your answers, the owner's rulings or the pre-check's fixes changed any section but \"Design review\".",
		"Prompt each: `Re-check. Revision: <N>. Round: <n>. Lens: <lens path>. Contract: <contract path>. Design: <design path>. Changed: <headings>. Challenges: <JSON>. Test notes: <JSON>. Next id: <PREFIX>-<n>. Return only the JSON object.`",
		"`Test notes`: every `testNotes` line the round returned, each once, in return order.",
		"Under `Round <n>:`, first write `Pre-check: <found> found, <fixed> fixed`, or `Pre-check: skipped`, for the pre-check that ran before that round.",
		"Put the quorum round's `testNotes` lines in the design PR's description under \"Test notes for the plan\", or \"None\" when there are none.",
		"Run the pre-check before the revision's first sweep.",
	} {
		if !slices.Contains(lines, "- "+text) {
			t.Errorf("%s lacks the whole line %q", skillPath, "- "+text)
		}
	}
	if strings.Contains(body, "Add 1 to the revision when your answers changed any section") {
		t.Errorf("%s keeps the revision rule that ignores the owner's rulings and the pre-check's fixes", skillPath)
	}
	modelLine := "- Dispatch `granite-chief` and `kt-22` on Opus, and every other lens on Sonnet."
	if n := strings.Count(body, "\n"+modelLine+"\n"); n != 2 {
		t.Errorf("%s has the model line %d times, want 2 (Sweep and Re-check)", skillPath, n)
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
			if strings.Contains(line, "Re-check.") && !strings.Contains(line, "Test notes: <JSON>.") {
				t.Errorf("%s prompt %q lacks %q", skillPath, line, "Test notes: <JSON>.")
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
