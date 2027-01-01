package scenarios_test

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

const jsonType = "application/json"

// contract is one OpenAPI document. Every answer that a scenario gets is checked
// against it, so a field that is missing or of another type fails the scenario
// that ran into it, also when the scenario is about something else.
type contract struct {
	name       string
	document   map[string]any
	operations []*operation
	compiler   *jsonschema.Compiler

	mu      sync.Mutex // the compiler is not safe for parallel use
	schemas map[string]*jsonschema.Schema
}

type operation struct {
	id, method, path string
	pattern          *regexp.Regexp
	fixed            int // characters outside parameters: /students/import is not /students/{id}
	responses        map[string]any
	pointer          string // of the responses in the document
	jsonBody         bool

	mu        sync.Mutex
	succeeded bool // being refused does not show that an operation works
}

var pathParameter = regexp.MustCompile(`\{\w+\}`)

func readContract(path string) (*contract, error) {
	text, err := os.ReadFile(path) //nolint:gosec // G304: the suite names the files.
	if err != nil {
		return nil, err
	}

	c := &contract{name: path, schemas: map[string]*jsonschema.Schema{}, compiler: jsonschema.NewCompiler()}
	if err := yaml.Unmarshal(text, &c.document); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	c.compiler.DefaultDraft(jsonschema.Draft2020)
	c.compiler.AssertFormat()

	if err := c.compiler.AddResource(c.name, c.document); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	paths := object(c.document).obj("paths")
	for path := range paths {
		for method, described := range paths.obj(path) {
			if !slices.Contains([]string{"get", "post", "put", "patch", "delete"}, method) {
				continue
			}

			c.operations = append(c.operations, newOperation(method, path, described))
		}
	}

	slices.SortFunc(c.operations, func(a, b *operation) int { return b.fixed - a.fixed })

	return c, nil
}

func newOperation(method, path string, described any) *operation {
	detail := asObject(described)
	literal := pathParameter.ReplaceAllString(path, "")
	pattern := pathParameter.ReplaceAllString(path, `[^/]+`) // No path has other special characters.

	found := &operation{
		id: detail.text("operationId"), method: strings.ToUpper(method), path: path,
		pattern: regexp.MustCompile("^" + pattern + "$"), fixed: len(literal),
		responses: detail.obj("responses"),
		pointer:   "/paths/" + escapePointer(path) + "/" + method + "/responses/",
	}

	if body, ok := detail["requestBody"]; ok {
		_, found.jsonBody = asObject(body).obj("content")[jsonType]
	}

	return found
}

func escapePointer(token string) string {
	return strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}

func (c *contract) find(method, path string) *operation {
	path, _, _ = strings.Cut(path, "?")
	for _, one := range c.operations {
		if one.method == method && one.pattern.MatchString(path) {
			return one
		}
	}

	return nil
}

// check fails the test when an answer is not one that the contract describes.
func (c *contract) check(t *testing.T, method, path string, answer reply, body []byte) {
	t.Helper()

	found := c.find(method, path)
	if found == nil {
		t.Errorf("%s has no %s %s", c.name, method, path)

		return
	}

	if answer.status < http.StatusBadRequest {
		found.mu.Lock()
		found.succeeded = true
		found.mu.Unlock()
	}

	status := strconv.Itoa(answer.status)

	described, ok := found.responses[status]
	if !ok {
		t.Errorf("%s: %s answers %s, which the contract does not mention: %s", c.name, found.id, status, body)

		return
	}

	pointer := found.pointer + status
	if ref, ok := asObject(described)["$ref"].(string); ok {
		pointer = strings.TrimPrefix(ref, "#")
		described = asObject(asObject(c.document["components"])["responses"])[pointer[strings.LastIndex(pointer, "/")+1:]]
	}

	content, ok := asObject(described)["content"]
	if !ok {
		if len(body) > 0 {
			t.Errorf("%s: %s %s should have no body: %s", c.name, found.id, status, body)
		}

		return
	}

	if _, isJSON := asObject(content)[jsonType]; !isJSON {
		return // A file: the scenario reads it.
	}

	if got := answer.header.Get("Content-Type"); !strings.HasPrefix(got, jsonType) {
		t.Errorf("%s: %s %s is %q, not JSON", c.name, found.id, status, got)

		return
	}

	schema, err := c.schema(pointer + "/content/" + escapePointer(jsonType) + "/schema")
	if err != nil {
		t.Errorf("%s: %s: %v", c.name, found.id, err)

		return
	}

	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err == nil {
		err = schema.Validate(value)
	}

	if err != nil {
		t.Errorf("%s: the answer %s of %s breaks the contract: %v\n%s", c.name, status, found.id, err, body)
	}
}

func (c *contract) schema(pointer string) (*jsonschema.Schema, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if known, ok := c.schemas[pointer]; ok {
		return known, nil
	}

	compiled, err := c.compiler.Compile(c.name + "#" + pointer)
	if err != nil {
		return nil, err
	}

	c.schemas[pointer] = compiled

	return compiled, nil
}

// uncalled lists the operations that no scenario used successfully.
func (c *contract) uncalled() []string {
	missing := []string{}

	for _, one := range c.operations {
		if !one.succeeded {
			missing = append(missing, one.id)
		}
	}

	slices.Sort(missing)

	return missing
}
