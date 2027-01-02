// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/shell"
	"latere.ai/x/wallfacer/internal/place"
)

// Serve implements [place.Commands]. What is in the file goes to the program alone: written into the
// copy it would be there for an agent too.
func (computer) Serve(ctx context.Context, program place.Program, starts func(), out io.Writer) error {
	dir, err := folderIn(program.Copy, program.Within)
	if err != nil {
		return fmt.Errorf("go to the folder of the program: %w", err)
	}
	given, err := variablesIn(variablesOf(program))
	if err != nil {
		return fmt.Errorf("read the variables: %w", err)
	}
	env := with(with(shell.Environment(), given), program.Env) // where a name comes twice the last one counts
	starts()
	return exited(shell.Serve(ctx, dir, program.Line, env, out))
}

// Print implements [place.Commands].
func (computer) Print(ctx context.Context, folder, line string, most place.Most) (place.Printed, error) {
	out, said := &capped{limit: most.Out}, &capped{limit: most.Said}
	err := exited(shell.Print(ctx, folder, line, out, said))
	return place.Printed{Out: out.kept.Bytes(), Said: said.kept.Bytes(), Cut: out.over}, err
}

// FreePorts implements [place.Commands].
func (computer) FreePorts(ctx context.Context, wanted []int) []int {
	ports := make([]int, len(wanted))
	var free net.ListenConfig
	for i, port := range wanted {
		l, err := free.Listen(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			l, err = free.Listen(ctx, "tcp", "127.0.0.1:0")
		}
		if err != nil {
			continue
		}
		// Open until all are found, so that no two are the same.
		defer func() { _ = l.Close() }()
		if at, ok := l.Addr().(*net.TCPAddr); ok {
			ports[i] = at.Port
		}
	}
	return ports
}

// folderIn returns the folder below another one in which a command runs. The shell would not say
// that it is the folder which is missing.
func folderIn(folder, within string) (string, error) {
	dir := filepath.Join(folder, filepath.FromSlash(within))
	_, err := os.Stat(dir)
	return dir, err
}

// variablesOf returns the path of the file with the variables of a program, or "".
func variablesOf(program place.Program) string {
	if program.Variables == "" || filepath.IsAbs(program.Variables) {
		return program.Variables
	}
	return filepath.Join(program.Folder, filepath.FromSlash(program.Within), filepath.FromSlash(program.Variables))
}

// variablesIn returns the variables of a file of the person, and none without a path.
func variablesIn(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return dotenv.Parse(content), nil
}

// with returns the variables of env, and more after them.
func with(env []string, more map[string]string) []string {
	for name, value := range more {
		env = append(env, name+"="+value)
	}
	return env
}

// exited says of a command that has run to its end how that was, in the words of the border.
func exited(err error) error {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return &place.Exited{Code: exit.ExitCode(), Text: err.Error()}
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return &place.Exited{Code: 0, Text: err.Error()}
	}
	return err
}

// capped keeps the beginning of what is written to it. The buffer is no part of its type:
// a program is copied into whatever has a ReadFrom without the limit.
type capped struct {
	kept  bytes.Buffer
	limit int
	over  bool
}

func (c *capped) Write(p []byte) (int, error) {
	room := c.limit - c.kept.Len()
	c.over = c.over || len(p) > room
	c.kept.Write(p[:min(len(p), room)])
	return len(p), nil
}
