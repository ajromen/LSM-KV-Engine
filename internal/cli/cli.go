package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/ajromen/LSM-KV-Engine/internal/commands"
	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

func RunCli(engine *core.Engine) {
	reader := bufio.NewReader(os.Stdin)
	printBanner()
	for {
		printReady("")

		line, _ := reader.ReadString('\n')
		line = strings.TrimSpace(line)

		if line == "" {
			continue
		}

		parts := strings.Fields(line)
		if res, found := commands.Execute(engine, line, false); found {
			printResult(res)
			continue
		}

		switch parts[0] {
		case "clear-all":
			handleClear(engine, parts)
		case "range-scan":
			handleRangeScan(engine, parts, reader)
		case "prefix-scan":
			handlePrefixScan(engine, parts, reader)
		case "range-iterate":
			handleRangeIterate(engine, parts, reader)
		case "prefix-iterate":
			handlePrefixIterate(engine, parts, reader)
		case "exit", "quit", "q":
			print(blue + "Exiting...")
			err := engine.Close()
			if err != nil {
				PrintError(fmt.Sprint("Closing error: ", err))
				os.Exit(1)
			}
			os.Exit(0)
		case "dataraw":
			if config.GetSettings().Debug {
				handleDataRaw(engine, parts)
				continue
			}
			PrintError(fmt.Sprint("Unknown command: ", parts[0]))
		case "print-wal":
			if config.GetSettings().Debug {
				handlePrintWal(engine)
				continue
			}
			PrintError(fmt.Sprint("Unknown command: ", parts[0]))
		default:
			PrintError(fmt.Sprint("Unknown command: ", parts[0]))
		}
	}
}
