package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const internalPath = "github.com/viettechno/vietedu/backend/internal/"

// violation explains why a file in package directory from (relative to
// internal/) must not import the package at path; empty means it may.
func violation(from, path string) string {
	target, ok := strings.CutPrefix(path, internalPath)
	if !ok {
		return ""
	}

	fromModule, _, _ := strings.Cut(from, "/")
	toModule, sub, _ := strings.Cut(target, "/")

	switch {
	case fromModule == toModule, toModule == "platform":
		return ""
	case fromModule == "platform":
		return "platform must not depend on a business module"
	case sub != "":
		return "only the root package of another module may be imported"
	default:
		return ""
	}
}

func TestModuleBoundaries(t *testing.T) {
	t.Parallel()

	checked := 0

	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		checked++

		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}

			assert.Empty(t, violation(filepath.ToSlash(filepath.Dir(path)), imported), "%s imports %s", path, imported)
		}

		return nil
	})
	require.NoError(t, err)
	assert.NotZero(t, checked)
}

func TestViolation(t *testing.T) {
	t.Parallel()

	assert.Empty(t, violation("finance", internalPath+"learning"))
	assert.Empty(t, violation("finance", internalPath+"finance/store"))
	assert.Empty(t, violation("finance", internalPath+"platform/db"))
	assert.Empty(t, violation("finance", "net/http"))
	assert.NotEmpty(t, violation("finance", internalPath+"learning/store"))
	assert.NotEmpty(t, violation("platform/db", internalPath+"identity"))
}
