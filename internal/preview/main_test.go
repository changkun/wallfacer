// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview_test

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/testenv"
)

// standIn is the first argument of this test when it is an app in place of the tests.
const standIn = "stand-in"

func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == standIn {
		os.Exit(runStandIn(os.Args[2], os.Args[3:]))
	}
	os.Exit(testenv.RunIsolated(m))
}

// app returns the command line that starts the stand-in.
func app(words ...string) string {
	return `"` + os.Args[0] + `" ` + standIn + " " + strings.Join(words, " ")
}

// runStandIn is an app that does what its first word says until it is told to end.
func runStandIn(does string, words []string) int {
	switch does {
	case "exit":
		code, _ := strconv.Atoi(words[0])
		fmt.Println("gives up")
		return code
	case "print": // the variables with these names
		for _, name := range words {
			fmt.Printf("%s=%s\n", name, os.Getenv(name))
		}
	case "append": // to a file
		f, err := os.OpenFile(words[0], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			fmt.Println(err)
			return 1
		}
		_, _ = f.WriteString("x")
		_ = f.Close()
	case "page": // at the port that it was given
		return serve(os.Getenv("PORT"), words)
	case "elsewhere": // at a port of its own, which it says
		return serve("0", words)
	case "parent": // of a program that has the page
		child := exec.Command(os.Args[0], append([]string{standIn}, words...)...)
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Run(); err != nil {
			fmt.Println(err)
		}
	case "silent":
		fmt.Println("works")
		untilTold()
	case "talk": // at the port that it was given, about something that is no page
		l, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("PORT"))
		if err != nil {
			fmt.Println(err)
			return 1
		}
		go func() {
			for {
				conn, err := l.Accept()
				if err != nil {
					return
				}
				_, _ = conn.Write([]byte("220 no page\r\n"))
				_ = conn.Close()
			}
		}()
		return serve("0", words)
	}
	return 0
}

func serve(port string, words []string) int {
	l, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	header, slowly := http.Header{}, false
	for _, word := range words {
		switch word {
		case "denies":
			header.Set("X-Frame-Options", "deny")
		case "for-itself":
			header.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'self'")
		case "for-the-console":
			header.Set("Content-Security-Policy", "frame-ancestors 'self' http://localhost:*")
			header.Set("X-Frame-Options", "SAMEORIGIN")
		case "ends-slowly":
			slowly = true
		}
	}
	go func() {
		_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			for name, values := range header {
				w.Header()[name] = values
			}
			dir, _ := os.Getwd()
			_, _ = fmt.Fprint(w, dir)
		}))
	}()
	if port == "0" {
		fmt.Printf("  \x1b[32m➜\x1b[0m  Local:   \x1b[36mhttp://127.0.0.1:\x1b[1m%d\x1b[22m/app/\x1b[0m\n", l.Addr().(*net.TCPAddr).Port)
	} else if slices.Contains(words, "below") {
		fmt.Printf("ready on http://0.0.0.0:%s/below.\n", port)
	} else {
		fmt.Println("listens")
	}
	untilTold()
	if slowly {
		time.Sleep(300 * time.Millisecond)
	}
	fmt.Println("says goodbye")
	return 0
}

func untilTold() {
	told := make(chan os.Signal, 1)
	signal.Notify(told, os.Interrupt, syscall.SIGTERM)
	<-told
}
