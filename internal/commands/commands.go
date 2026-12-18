package commands

import (
	"strings"

	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

type Handler func(e *core.Engine, args []string) Result

type Command struct {
	Name string
	Run  Handler
	Web  bool // allowed in the web demo?
}

var registry = map[string]Command{}

func register(c Command) { registry[c.Name] = c }

func Lookup(name string) (Command, bool) {
	c, ok := registry[name]
	return c, ok
}

func Execute(e *core.Engine, line string, webOnly bool) (Result, bool) {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return Fail("empty command"), true
	}
	switch parts[0] {
	case "help":
		return OK("%s", Help(webOnly)), true
	case "help-probabilistic":
		return OK("%s", HelpProbabilistic()), true
	}
	cmd, ok := registry[parts[0]]
	if !ok || (webOnly && !cmd.Web) {
		return Fail("Unknown command: %s", parts[0]), ok
	}
	return cmd.Run(e, parts), true
}
