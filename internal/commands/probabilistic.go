package commands

import (
	"strconv"
	"strings"

	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

func init() {
	register(Command{Name: "bf-create", Run: bfCreate, Web: true})
	register(Command{Name: "bf-add", Run: bfAdd, Web: true})
	register(Command{Name: "bf-contains", Run: bfContains, Web: true})
	register(Command{Name: "bf-delete", Run: bfDelete, Web: true})

	register(Command{Name: "cms-create", Run: cmsCreate, Web: true})
	register(Command{Name: "cms-add", Run: cmsAdd, Web: true})
	register(Command{Name: "cms-freq", Run: cmsFreq, Web: true})
	register(Command{Name: "cms-delete", Run: cmsDelete, Web: true})

	register(Command{Name: "hll-create", Run: hllCreate, Web: true})
	register(Command{Name: "hll-add", Run: hllAdd, Web: true})
	register(Command{Name: "hll-count", Run: hllCount, Web: true})
	register(Command{Name: "hll-delete", Run: hllDelete, Web: true})

	register(Command{Name: "sh-store", Run: shStore, Web: true})
	register(Command{Name: "sh-dist", Run: shDist, Web: true})
	register(Command{Name: "sh-delete", Run: shDelete, Web: true})
}

func bfCreate(e *core.Engine, p []string) Result {
	if len(p) != 4 {
		return Fail("Usage: bf-create <name> <expectedElements> <falsePositiveRate>")
	}
	n, err := strconv.ParseUint(p[2], 10, 64)
	if err != nil {
		return Fail("expectedElements must be a positive integer")
	}
	fp, err := strconv.ParseFloat(p[3], 64)
	if err != nil {
		return Fail("falsePositiveRate must be a number")
	}
	if err := e.BFCreate(p[1], uint(n), fp); err != nil {
		return FailErr("bf-create: ", err)
	}
	return OK("BloomFilter '%s' created", p[1])
}

func bfAdd(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: bf-add <name> <element>")
	}
	if err := e.BFAdd(p[1], []byte(p[2])); err != nil {
		return FailErr("bf-add: ", err)
	}
	return OK("Added '%s' to BloomFilter '%s'", p[2], p[1])
}

func bfContains(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: bf-contains <name> <element>")
	}
	ok, err := e.BFContains(p[1], []byte(p[2]))
	if err != nil {
		return FailErr("bf-contains: ", err)
	}
	if ok {
		return OK("'%s' might be in BloomFilter '%s'", p[2], p[1])
	}
	return Fail("'%s' is definitely NOT in BloomFilter '%s'", p[2], p[1])
}

func bfDelete(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: bf-delete <name>")
	}
	if err := e.BFDelete(p[1]); err != nil {
		return FailErr("bf-delete: ", err)
	}
	return OK("BloomFilter '%s' deleted", p[1])
}

func cmsCreate(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: cms-create <name>")
	}
	if err := e.CMSCreate(p[1]); err != nil {
		return FailErr("cms-create: ", err)
	}
	return OK("CountMinSketch '%s' created", p[1])
}

func cmsAdd(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: cms-add <name> <event>")
	}
	if err := e.CMSAdd(p[1], []byte(p[2])); err != nil {
		return FailErr("cms-add: ", err)
	}
	return OK("Added '%s' to CountMinSketch '%s'", p[2], p[1])
}

func cmsFreq(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: cms-freq <name> <event>")
	}
	freq, err := e.CMSFrequency(p[1], []byte(p[2]))
	if err != nil {
		return FailErr("cms-freq: ", err)
	}
	return OK("Estimated frequency of '%s' in '%s': %d", p[2], p[1], freq)
}

func cmsDelete(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: cms-delete <name>")
	}
	if err := e.CMSDelete(p[1]); err != nil {
		return FailErr("cms-delete: ", err)
	}
	return OK("CountMinSketch '%s' deleted", p[1])
}

func hllCreate(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: hll-create <name>")
	}
	if err := e.HLLCreate(p[1]); err != nil {
		return FailErr("hll-create: ", err)
	}
	return OK("HyperLogLog '%s' created", p[1])
}

func hllAdd(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: hll-add <name> <element>")
	}
	if err := e.HLLAdd(p[1], []byte(p[2])); err != nil {
		return FailErr("hll-add: ", err)
	}
	return OK("Added '%s' to HyperLogLog '%s'", p[2], p[1])
}

func hllCount(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: hll-count <name>")
	}
	n, err := e.HLLCardinality(p[1])
	if err != nil {
		return FailErr("hll-count: ", err)
	}
	return OK("Estimated cardinality of '%s': %d", p[1], n)
}

func hllDelete(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: hll-delete <name>")
	}
	if err := e.HLLDelete(p[1]); err != nil {
		return FailErr("hll-delete: ", err)
	}
	return OK("HyperLogLog '%s' deleted", p[1])
}

func shStore(e *core.Engine, p []string) Result {
	if len(p) < 3 {
		return Fail("Usage: sh-store <name> <text...>")
	}
	text := strings.Join(p[2:], " ")
	if err := e.SimHashStore(p[1], text); err != nil {
		return FailErr("sh-store: ", err)
	}
	return OK("SimHash for '%s' stored", p[1])
}

func shDist(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: sh-dist <name1> <name2>")
	}
	d, err := e.SimHashDistance(p[1], p[2])
	if err != nil {
		return FailErr("sh-dist: ", err)
	}
	return OK("Hamming distance between '%s' and '%s': %d", p[1], p[2], d)
}

func shDelete(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: sh-delete <name>")
	}
	if err := e.SimHashDelete(p[1]); err != nil {
		return FailErr("sh-delete: ", err)
	}
	return OK("SimHash '%s' deleted", p[1])
}
