// Command gpu tests or builds with the renderer patch for the pinned MyGo.
// It uses a temporary workspace, leaving go.mod and the module cache intact.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const module = "github.com/egoist/mygo"
const version = "v0.7.1-0.20261027023711-da3657e7f86a"

//go:embed renderer.patch
var patch []byte

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		var e *exec.ExitError
		if errors.As(err, &e) {
			os.Exit(e.ExitCode())
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || (args[0] != "build" && args[0] != "test") {
		return errors.New("usage: go run ./scripts/gpu build [mygo flags] | test [go test flags and packages]")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "mygo.json")); err != nil {
		return errors.New("run from the root of mygo-cloudmusic")
	}
	list := exec.Command("go", "list", "-m", "-json", module)
	list.Stderr = os.Stderr
	out, err := list.Output()
	if err != nil {
		return err
	}
	var m struct {
		Dir, Version string
		Replace      *struct{}
	}
	if err := json.Unmarshal(out, &m); err != nil {
		return err
	}
	if m.Version != version || m.Replace != nil || m.Dir == "" {
		return fmt.Errorf("renderer.patch requires the unmodified %s@%s, run go mod download first", module, version)
	}

	temp, err := os.MkdirTemp("", "mygo-renderer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	local := filepath.Join(temp, "mygo")
	if err := os.CopyFS(local, os.DirFS(m.Dir)); err != nil {
		return err
	}
	apply := exec.Command("git", "apply", "--whitespace=error", "-")
	apply.Dir, apply.Stderr = local, os.Stderr
	apply.Stdin = bytes.NewReader(bytes.ReplaceAll(patch, []byte("\r\n"), []byte("\n")))
	if err := apply.Run(); err != nil {
		return fmt.Errorf("apply renderer.patch to temporary copy: %w", err)
	}
	work := filepath.Join(temp, "go.work")
	data := fmt.Sprintf("go 1.27.3\nuse %q\nreplace %s => ./mygo\n", filepath.ToSlash(root), module)
	if err := os.WriteFile(work, []byte(data), 0600); err != nil {
		return err
	}
	if args[0] == "build" {
		args = append([]string{"tool", "mygo"}, args...)
	}
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "GOWORK="+work)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	fmt.Fprintln(os.Stderr, "MyGo renderer", version)
	return cmd.Run()
}
