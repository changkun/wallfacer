// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/migrate"
)

// RunAuth dispatches the `wallfacer auth` subcommand:
//
//	wallfacer auth login    — sign in at latere.ai, or connect to a server
//	wallfacer auth logout   — undo it
//	wallfacer auth whoami   — print who that is
//
// The sign-in at latere.ai is the one of this computer: the console and the latere command have
// the same, see package login. The connections to servers are kept beside the settings of
// wallfacer in configDir.
func RunAuth(configDir string, args []string) {
	if len(args) == 0 {
		printAuthUsage()
		os.Exit(2)
	}
	commands := map[string]func(ctx context.Context, configDir string, args []string) error{
		"login": runAuthLogin, "logout": runAuthLogout, "whoami": runAuthWhoami,
	}
	switch run, known := commands[args[0]]; {
	case known:
		// The commands say what goes wrong themselves, and their libraries log it once more.
		slog.SetLogLoggerLevel(slog.LevelError)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := run(ctx, configDir, args[1:])
		stop()
		if err != nil {
			_, _ = fmt.Fprintf(plainText{os.Stderr}, "wallfacer auth %s: %v\n", args[0], err)
			os.Exit(1)
		}
	case slices.Contains([]string{"-help", "--help", "-h"}, args[0]):
		printAuthUsage()
	default:
		fmt.Fprintf(os.Stderr, "wallfacer auth: unknown command %q\n\n", args[0])
		printAuthUsage()
		os.Exit(2)
	}
}

func printAuthUsage() {
	fmt.Fprint(os.Stderr, `Connect this computer to a server of your own, or sign in at latere.ai.

Usage:
  wallfacer auth login --server <address>   Connect this computer to an organization at a server
  wallfacer auth login                      Sign in at latere.ai
  wallfacer auth logout                     Undo both
  wallfacer auth whoami                     Print who you are there

Both ways to log in show a page to open in the browser. A computer can be connected to
several organizations, at one server or at several.

Flags (login):
  --server=<address>  The server that 'wallfacer web' runs, such as https://wallfacer.example.com.
  --name=<name>       What the server calls this computer; its own name if left out.
  --no-browser        Do not open the page automatically.
  --org=<id>          Sign in at latere.ai for this organization, and not for yourself.

Flags (logout):
  --server            Disconnect from all servers and stay signed in at latere.ai.
  --server <address>  The same for the organizations at one server.

There is one sign-in at latere.ai for this computer. The console of wallfacer and the latere
command have the same: who signs in or out with one of them does so for all. The connections to
servers are kept beside the env file of wallfacer. A running wallfacer takes up both by itself.
`)
}

// joinerIn returns what connects this computer to servers, and keeps that beside the env file.
func joinerIn(p backup.Place) (joiner, error) {
	if err := migrate.Organizations(p); err != nil {
		return joiner{}, err
	}
	return joiner{kept: client.In(p.EnvFile), out: plainText{os.Stderr}}, nil
}

func runAuthLogin(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth login", flag.ExitOnError)
	server := fs.String("server", "", "address of the server to connect this computer to, in place of latere.ai")
	name := fs.String("name", client.ComputerName(), "what the server calls this computer (with --server)")
	home, envFile := homeFlag(fs), envFileFlag(fs)
	authURL := fs.String("auth-url", "", "address of the sign-in service, in place of AUTH_URL and latere.ai")
	clientID := fs.String("client-id", "", "OAuth client id, in place of AUTH_CLIENT_ID and that of wallfacer")
	scopes := fs.String("scopes", "", "space-separated scopes, in place of the usual ones")
	orgID := fs.String("org", "", "sign in for the organization with this ID (empty for yourself, as without it)")
	personal := fs.Bool("personal", false, "sign in for yourself when the present sign-in is for an organization (not with an --org)")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser automatically")
	_ = fs.Parse(args) // it exits on an error
	place := placeOf(configDir, *home, "", *envFile)
	open := openBrowser
	if *noBrowser {
		open = nil
	}
	if fsSet(fs, "server") {
		j, err := joinerIn(place)
		if err != nil {
			return err
		}
		j.open = open
		return j.join(ctx, *server, *name)
	}
	if *personal && *orgID != "" {
		return errors.New("--personal and --org name two different contexts; use one of them")
	}

	config, issuer, err := latereSettings(place)
	if err != nil {
		return err
	}
	config.AuthURL, config.ClientID = cmp.Or(*authURL, config.AuthURL), cmp.Or(*clientID, config.ClientID)
	config.Scopes = splitFields(*scopes)
	keeper, err := openLatere(ctx, config, issuer)
	if err != nil {
		return err
	}
	l := latereLogin{keeper: keeper, returnsTo: cmp.Or(config.RedirectURL, login.BrowserReturnsTo), out: plainText{os.Stderr}, open: open}
	return l.run(ctx, *orgID, *personal || fsSet(fs, "org"))
}

func runAuthLogout(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth logout", flag.ExitOnError)
	var servers serverFlag
	fs.Var(&servers, "server", "disconnect from all servers, or from the one with the `address` behind it, and stay signed in at latere.ai")
	home, envFile := homeFlag(fs), envFileFlag(fs)
	_ = fs.Parse(args) // it exits on an error

	server, err := servers.address(fs.Arg(0))
	if err != nil {
		return err
	}
	place := placeOf(configDir, *home, "", *envFile)
	j, err := joinerIn(place)
	if err != nil {
		return err
	}
	left, err := j.leave(ctx, server)
	if err != nil {
		return err
	}
	if servers.set {
		if left == 0 {
			fmt.Fprintln(os.Stderr, "This computer is not connected to "+cmp.Or(string(server), "a server")+".")
		}
		return nil
	}
	keeper, err := latereAccount(ctx, place)
	if err != nil {
		return err
	}
	if err := keeper.End(ctx); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Signed out at latere.ai. The latere command is signed out as well.")
	return nil
}

// serverFlag is the --server of a logout, which stands alone or has the address of a server.
type serverFlag struct {
	set bool
	one string
}

func (s *serverFlag) String() string { return s.one }

// IsBoolFlag lets it stand alone. An address behind it is then an argument.
func (s *serverFlag) IsBoolFlag() bool { return true }

func (s *serverFlag) Set(value string) error {
	s.set = true
	if value != "true" {
		s.one = value
	}
	return nil
}

// address returns the server that is meant, with the argument behind the flag, and "" for
// all of them.
func (s *serverFlag) address(argument string) (client.Server, error) {
	one := cmp.Or(s.one, argument)
	if one == "" {
		return "", nil
	}
	if !s.set {
		return "", fmt.Errorf("what is %q? The address of a server stands behind --server", one)
	}
	address, err := joining.ServerAddress(one)
	return client.Server(address), err
}

func runAuthWhoami(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth whoami", flag.ExitOnError)
	home, envFile := homeFlag(fs), envFileFlag(fs)
	_ = fs.Parse(args) // it exits on an error

	place := placeOf(configDir, *home, "", *envFile)
	j, err := joinerIn(place)
	if err != nil {
		return err
	}
	joined, err := j.show(ctx)
	if err != nil {
		return err
	}
	keeper, err := latereAccount(ctx, place)
	if err != nil {
		return err
	}
	return showLatere(ctx, plainText{os.Stderr}, keeper, joined == 0)
}

// splitFields splits s on spaces, commas, tabs and newlines, discarding empty
// fields. Used to parse OAuth scope lists.
func splitFields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n'
	})
}

// fsSet reports whether a flag was explicitly set on the command line.
func fsSet(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}
