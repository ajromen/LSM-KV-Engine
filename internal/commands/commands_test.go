package commands

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

func newTestEngine(t *testing.T) *core.Engine {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	cfg, err := config.NewDefaultConfig()
	if err != nil {
		t.Fatalf("NewDefaultConfig: %v", err)
	}
	cfg.SavePath = t.TempDir()
	config.TESTSetSettings(cfg)

	e, err := core.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func TestBasicCommands(t *testing.T) {
	e := newTestEngine(t)

	res, found := Execute(e, "put a 1", true)
	if !found || res.Kind != KindSuccess || res.HTTPStatus() != http.StatusOK || res.Text != "Put: a OK" {
		t.Fatalf("put: got (%+v, %v)", res, found)
	}

	res, found = Execute(e, "get a", true)
	if !found || res.Kind != KindSuccess || res.HTTPStatus() != http.StatusOK || res.Text != "1" {
		t.Fatalf("get a: got (%+v, %v)", res, found)
	}

	res, found = Execute(e, "get nope", true)
	if !found || res.Kind != KindError || res.HTTPStatus() != http.StatusNotFound {
		t.Fatalf("get nope: got (%+v, %v), status=%d", res, found, res.HTTPStatus())
	}

	res, found = Execute(e, "del a", true)
	if !found || res.Kind != KindSuccess || res.HTTPStatus() != http.StatusOK || res.Text != "Delete: a OK" {
		t.Fatalf("del a: got (%+v, %v)", res, found)
	}

	res, found = Execute(e, "put a", true)
	if !found || res.Kind != KindError || res.HTTPStatus() != http.StatusBadRequest {
		t.Fatalf("put usage: got (%+v, %v), status=%d", res, found, res.HTTPStatus())
	}

	res, found = Execute(e, "list-sstables", true)
	if !found || res.Kind != KindSuccess {
		t.Fatalf("list-sstables: got (%+v, %v)", res, found)
	}
}

func TestTTLBatchAndProbabilistic(t *testing.T) {
	e := newTestEngine(t)

	if res, found := Execute(e, "put k v 10s", true); !found || res.Kind != KindSuccess {
		t.Fatalf("put ttl: got (%+v, %v)", res, found)
	}
	if res, found := Execute(e, "ttl k", true); !found || res.Kind != KindSuccess {
		t.Fatalf("ttl k: got (%+v, %v)", res, found)
	}
	if res, found := Execute(e, "expire k 20s", true); !found || res.Kind != KindSuccess {
		t.Fatalf("expire k: got (%+v, %v)", res, found)
	}

	if res, found := Execute(e, "batch-write x 1 y 2", true); !found || res.Kind != KindSuccess {
		t.Fatalf("batch-write: got (%+v, %v)", res, found)
	}
	if res, found := Execute(e, "batch-delete x y", true); !found || res.Kind != KindSuccess {
		t.Fatalf("batch-delete: got (%+v, %v)", res, found)
	}

	for _, cmd := range []string{
		"bf-create bf1 100 0.01",
		"bf-add bf1 foo",
		"bf-contains bf1 foo",
		"bf-delete bf1",
		"cms-create cms1",
		"cms-add cms1 ev",
		"cms-freq cms1 ev",
		"cms-delete cms1",
		"hll-create hll1",
		"hll-add hll1 el",
		"hll-count hll1",
		"hll-delete hll1",
		"sh-store sh1 hello world",
		"sh-store sh2 hello there",
		"sh-dist sh1 sh2",
		"sh-delete sh1",
	} {
		if res, found := Execute(e, cmd, true); !found || res.Kind != KindSuccess {
			t.Fatalf("%s: got (%+v, %v)", cmd, res, found)
		}
	}
}

func TestScannersAndInteractiveUnavailable(t *testing.T) {
	e := newTestEngine(t)

	for _, cmd := range []string{
		"range-scan a z 10",
		"prefix-scan a 10",
		"range-iterate a z",
		"prefix-iterate a",
		"clear-all",
		"exit",
		"dataraw 1",
		"print-wal",
	} {
		res, found := Execute(e, cmd, true)
		if found || res.Kind != KindError || res.HTTPStatus() != http.StatusBadRequest {
			t.Fatalf("%s should be unavailable: got (%+v, %v)", cmd, res, found)
		}
	}
}

func TestHelpFiltering(t *testing.T) {
	e := newTestEngine(t)

	webHelp, found := Execute(e, "help", true)
	if !found || webHelp.Kind != KindSuccess {
		t.Fatalf("web help: got (%+v, %v)", webHelp, found)
	}
	for _, hidden := range []string{"range-scan", "prefix-scan", "range-iterate", "prefix-iterate", "clear-all"} {
		if strings.Contains(webHelp.Text, hidden) {
			t.Fatalf("web help should not mention %q", hidden)
		}
	}

	cliHelp, found := Execute(e, "help", false)
	if !found || cliHelp.Kind != KindSuccess {
		t.Fatalf("cli help: got (%+v, %v)", cliHelp, found)
	}
	for _, visible := range []string{"range-scan", "prefix-scan", "range-iterate", "prefix-iterate", "clear-all"} {
		if !strings.Contains(cliHelp.Text, visible) {
			t.Fatalf("cli help should mention %q", visible)
		}
	}

	probHelp, found := Execute(e, "help-probabilistic", true)
	if !found || probHelp.Kind != KindSuccess || !strings.Contains(probHelp.Text, "bf-create") {
		t.Fatalf("help-probabilistic: got (%+v, %v)", probHelp, found)
	}
}
