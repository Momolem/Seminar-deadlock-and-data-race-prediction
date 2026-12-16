package main

import (
	"fmt"
	"os"
	"sort"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/pointer"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// Usage: ptsdemo <file.go> <module-dir>
// Prints the points-to set of every pointer-typed value (parameters and
// instruction results) of the main package.
func main() {
	if len(os.Args) != 3 {
		fmt.Println("usage: ptsdemo <file.go> <module-dir>")
		os.Exit(1)
	}
	file, modDir := os.Args[1], os.Args[2]

	cfg := &packages.Config{Mode: packages.LoadAllSyntax, Dir: modDir}
	pkgs, err := packages.Load(cfg, "file="+file)
	check(err)
	if len(pkgs) == 0 || len(pkgs[0].Errors) > 0 {
		fmt.Println("package errors")
		os.Exit(1)
	}

	prog, ssaPkgs := ssautil.AllPackages(pkgs, 0)
	prog.Build()
	var mainPkg *ssa.Package
	for _, p := range ssaPkgs {
		if p != nil && p.Pkg.Path() == pkgs[0].PkgPath {
			mainPkg = p
		}
	}
	if mainPkg == nil {
		fmt.Println("main package not found")
		os.Exit(1)
	}

	var funcs []*ssa.Function
	for fn := range ssautil.AllFunctions(prog) {
		if fn.Package() == mainPkg {
			funcs = append(funcs, fn)
		}
	}

	seen := map[ssa.Value]bool{}
	var queries []ssa.Value
	add := func(v ssa.Value) {
		if !seen[v] && pointer.CanPoint(v.Type()) {
			seen[v] = true
			queries = append(queries, v)
		}
	}
	for _, fn := range funcs {
		for _, p := range fn.Params {
			add(p)
		}
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				if v, ok := instr.(ssa.Value); ok {
					add(v)
				}
			}
		}
	}

	config := &pointer.Config{Mains: []*ssa.Package{mainPkg}}
	for _, v := range queries {
		config.AddQuery(v)
	}
	result, err := pointer.Analyze(config)
	check(err)

	sort.Slice(queries, func(i, j int) bool {
		return prog.Fset.Position(queries[i].Pos()).Offset < prog.Fset.Position(queries[j].Pos()).Offset
	})

	for _, v := range queries {
		fmt.Printf("%-12s %-10s line %-3d %-30s pts = {", v.Parent().Name(), v.Name(), prog.Fset.Position(v.Pos()).Line, v.String())
		labels := result.Queries[v].PointsTo().Labels()
		for i, l := range labels {
			if i > 0 {
				fmt.Print(", ")
			}
			fmt.Printf("line %d", prog.Fset.Position(l.Value().Pos()).Line)
		}
		fmt.Println("}")
	}
}

func check(err error) {
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
