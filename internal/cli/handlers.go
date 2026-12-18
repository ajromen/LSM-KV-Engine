package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

func handleClear(engine *core.Engine, parts []string) {
	if len(parts) != 1 {
		PrintError(fmt.Sprint("Usage: clear-all"))
		return
	}
	fmt.Print(red + "DELETE ALL DATA? (yes/N): " + reset)
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(answer)
	if answer != "yes" {
		PrintError(fmt.Sprint("Aborted."))
		return
	}
	if err := engine.ClearAll(false); err != nil {
		PrintError(fmt.Sprint("ClearAll:", err))
		return
	}
	PrintSuccess(fmt.Sprint("ClearAll: OK"))
}
