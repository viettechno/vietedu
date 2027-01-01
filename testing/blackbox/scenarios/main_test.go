// Package scenarios_test checks a running system through its public API, as the
// web app calls it. It is a Go module of its own, so it cannot import the
// backend. The scenarios are described in docs/vi/kiem-thu.
package scenarios_test

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// minCoverage is the share of the API's operations, in percent, that the whole suite must call.
const minCoverage = 95

// The defaults are the ports of `make test-stack-up`.
var (
	apiURL     = setting("BLACKBOX_API_URL", "http://127.0.0.1:18100")
	webURL     = setting("BLACKBOX_WEB_URL", "http://127.0.0.1:18101")
	opsURL     = setting("BLACKBOX_OPS_URL", "http://127.0.0.1:18104")
	mailpitURL = setting("BLACKBOX_MAILPIT_URL", "http://127.0.0.1:18102")
	// databaseURL is only for moving time: see clock_test.go.
	databaseURL = setting("BLACKBOX_DATABASE_URL", "postgres://vietedu_owner:owner_dev@127.0.0.1:15443/vietedu?sslmode=disable")
	// createAdmin is the command that whoever runs the server uses; the email and the name are added to it.
	createAdmin = os.Getenv("BLACKBOX_CREATE_ADMIN")

	appContract, opsContract *contract
)

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return strings.TrimSuffix(value, "/")
	}

	return fallback
}

func TestMain(m *testing.M) {
	flag.Parse()
	os.Exit(run(m))
}

func run(m *testing.M) int {
	var err error
	if appContract, err = readContract("../../../api/openapi.yaml"); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	if opsContract, err = readContract("../../../api/ops.yaml"); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	if err := ready(); err != nil {
		fmt.Fprintf(os.Stderr, "The system is not running (%v). Start it with: make test-stack-up\n", err)

		return 1
	}

	status := m.Run()
	if status == 0 && flag.Lookup("test.run").Value.String() == "" {
		return coverage()
	}

	return status
}

func ready() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, site := range []string{apiURL, opsURL} {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, site+"/readyz", nil)
		if err != nil {
			return err
		}

		answer, err := http.DefaultClient.Do(request)
		if err != nil {
			return err
		}

		_ = answer.Body.Close()

		if answer.StatusCode != http.StatusOK {
			return fmt.Errorf("%s/readyz: %s", site, answer.Status) //nolint:err113 // Only printed.
		}
	}

	return nil
}

func coverage() int {
	all, missing := 0, []string{}
	for _, one := range []*contract{appContract, opsContract} {
		all += len(one.operations)
		missing = append(missing, one.uncalled()...)
	}

	percent := 100 * (all - len(missing)) / all
	fmt.Printf("API coverage: %d of %d operations (%d%%). Not called: %s\n",
		all-len(missing), all, percent, strings.Join(missing, ", "))

	if percent < minCoverage {
		fmt.Fprintf(os.Stderr, "Below %d%%: write a scenario for the new operations.\n", minCoverage)

		return 1
	}

	return 0
}
