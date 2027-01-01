// Package traceability_test checks that the scenarios of docs/vi/kiem-thu, the
// tests that run them and the acceptance list of the PRD agree. It needs only
// the files of the repository.
package traceability_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	root = "../../../"
	docs = root + "docs/vi/"
	api  = "API"
	web  = "Web"
)

var (
	heading   = regexp.MustCompile(`(?m)^### (E2E-[A-Z]{3}-\d{3}) · (.+)$`)
	facts     = regexp.MustCompile(`(?m)^\*\*Ưu tiên:\*\* (P[123]) · \*\*Kiểm tra:\*\* (.+) · \*\*Chạy bằng:\*\* (API|Web|API \+ Web|Thủ công)$`)
	goTest    = regexp.MustCompile(`// Scenario: (E2E-[A-Z]{3}-\d{3})\.\n(?://.*\n)*func Test`)
	goTests   = regexp.MustCompile(`(?m)^func Test\w+\(t `)
	webTest   = regexp.MustCompile(`(?m)^test\('(E2E-[A-Z]{3}-\d{3}) · (.+)', async`)
	webTests  = regexp.MustCompile(`(?m)^test(\.(skip|only|fixme|fail))?\(`)
	accepted  = regexp.MustCompile(`(?m)^\| ([A-Z]{3}-\d{2})\s*\|`)
	reference = regexp.MustCompile(`(PRD|Gói) [A-Z]{3}-\d{2}\b`)
	exempted  = regexp.MustCompile(`(?m)^\| ((?:PRD|Gói) [A-Z]{3}-\d{2}) \|`)
)

type scenario struct{ title, covers, by string }

func read(t *testing.T, pattern string) string {
	t.Helper()

	names, err := filepath.Glob(pattern)
	require.NoError(t, err)
	require.NotEmpty(t, names, pattern)

	all := strings.Builder{}

	for _, name := range names {
		text, err := os.ReadFile(name) //nolint:gosec // Files of the repository.
		require.NoError(t, err)
		all.Write(text)
		all.WriteByte('\n')
	}

	return all.String()
}

func scenarios(t *testing.T) map[string]scenario {
	t.Helper()

	text := read(t, docs+"kiem-thu/*.md")
	places := heading.FindAllStringSubmatchIndex(text, -1)
	require.NotEmpty(t, places)
	require.Len(t, places, strings.Count(text, "\n### E2E-"), "a heading is not written as `### E2E-XXX-000 · Title`")

	found := map[string]scenario{}

	for i, place := range places {
		end := len(text)
		if i+1 < len(places) {
			end = places[i+1][0]
		}

		id, body := text[place[2]:place[3]], text[place[1]:end]
		assert.NotContains(t, found, id, "documented twice")

		line := facts.FindStringSubmatch(body)
		require.NotNil(t, line, "%s has no line with Ưu tiên, Kiểm tra and Chạy bằng", id)

		for _, part := range []string{"**Chuẩn bị:**", "**Các bước**", "**Kết quả mong đợi**"} {
			assert.Contains(t, body, part, id)
		}

		found[id] = scenario{title: text[place[4]:place[5]], covers: line[2], by: line[3]}
	}

	return found
}

// What a scenario says about its tests is true, in both directions.
func TestScenariosHaveTheirTests(t *testing.T) {
	t.Parallel()

	code, specs := read(t, "../scenarios/*_test.go"), read(t, root+"testing/e2e/tests/*.spec.ts")
	byAPI, byWeb := map[string]bool{}, map[string]string{}

	for _, one := range goTest.FindAllStringSubmatch(code, -1) {
		byAPI[one[1]] = true
	}

	for _, one := range webTest.FindAllStringSubmatch(specs, -1) {
		byWeb[one[1]] = one[2]
	}

	// TestMain has another parameter, so it is not one of them.
	assert.Len(t, byAPI, len(goTests.FindAllString(code, -1)), "each API test has a `// Scenario: E2E-XXX-000.` of its own")
	assert.Len(t, byWeb, len(webTests.FindAllString(specs, -1)), "each web test has the title `E2E-XXX-000 · Title`, and none is skipped")

	documented := scenarios(t)
	for id, one := range documented {
		assert.Equal(t, strings.Contains(one.by, api), byAPI[id], "%s: API test", id)

		title, exists := byWeb[id]
		assert.Equal(t, strings.Contains(one.by, web), exists, "%s: web test", id)

		if exists {
			assert.Equal(t, one.title, title, id)
		}
	}

	for id := range byAPI {
		assert.Contains(t, documented, id, "the test has no scenario in docs/vi/kiem-thu")
	}

	for id := range byWeb {
		assert.Contains(t, documented, id, "the test has no scenario in docs/vi/kiem-thu")
	}
}

// Every acceptance criterion has a scenario, or a reason in index.md why not.
func TestAcceptanceCriteriaAreCovered(t *testing.T) {
	t.Parallel()

	wanted := map[string]bool{}

	for file, prefix := range map[string]string{"prd-v1.2.md": "PRD ", "goi-dich-vu.md": "Gói "} {
		for _, one := range accepted.FindAllStringSubmatch(read(t, docs+file), -1) {
			wanted[prefix+one[1]] = true
		}
	}

	require.Greater(t, len(wanted), 60)

	covered := map[string]bool{}

	for id, one := range scenarios(t) {
		for _, criterion := range reference.FindAllString(one.covers, -1) {
			covered[criterion] = true

			assert.True(t, wanted[criterion], "%s names %s, which does not exist", id, criterion)
		}
	}

	without := map[string]bool{}
	for _, one := range exempted.FindAllStringSubmatch(read(t, docs+"kiem-thu/index.md"), -1) {
		without[one[1]] = true

		assert.True(t, wanted[one[1]], "index.md names %s, which does not exist", one[1])
	}

	for criterion := range wanted {
		assert.NotEqual(t, covered[criterion], without[criterion],
			"%s needs a scenario, or a line in the table of index.md, and not both", criterion)
	}
}
