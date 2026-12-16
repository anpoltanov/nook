package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/anpoltanov/nook/internal/auth"
	"github.com/anpoltanov/nook/internal/config"
	"github.com/anpoltanov/nook/internal/store"
)

func userCommand(cfg config.Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: nook user add <username> [--admin] | nook user password <username>")
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	switch args[0] {
	case "add":
		return cliUserErr(addUser(context.Background(), st, cfg, args[1:]))
	case "password":
		return cliUserErr(setUserPassword(context.Background(), st, args[1:]))
	default:
		return fmt.Errorf("nook user: unknown command %q", args[0])
	}
}

func addUser(ctx context.Context, st store.Store, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("user add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	admin := fs.Bool("admin", false, "")
	display := fs.String("display-name", "", "")
	email := fs.String("email", "", "")
	locale := fs.String("locale", cfg.DefaultLocale, "")
	zone := fs.String("timezone", cfg.DefaultTimezone, "")
	passwordFlag := fs.String("password", "", "")
	username, err := parseUserArgs(fs, args)
	if err != nil {
		return err
	}
	password, err := passwordFrom(*passwordFlag)
	if err != nil {
		return err
	}
	_, err = auth.CreateAccount(ctx, st, auth.Account{
		Username:    username,
		DisplayName: *display,
		Email:       *email,
		Password:    password,
		Locale:      *locale,
		Timezone:    *zone,
		IsAdmin:     *admin,
	}, auth.Recommended(), false)
	return err
}

func setUserPassword(ctx context.Context, st store.Store, args []string) error {
	fs := flag.NewFlagSet("user password", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	passwordFlag := fs.String("password", "", "")
	username, err := parseUserArgs(fs, args)
	if err != nil {
		return err
	}
	password, err := passwordFrom(*passwordFlag)
	if err != nil {
		return err
	}
	if err := auth.CheckPassword(password); err != nil {
		return err
	}
	username, err = auth.NormalizeUsername(username)
	if err != nil {
		return err
	}
	user, err := st.UserByUsername(ctx, username)
	if err != nil {
		return err
	}
	hash, err := auth.Hash(password, auth.Recommended())
	if err != nil {
		return err
	}
	return st.ReplacePassword(ctx, user.ID, hash, "")
}

// parseUserArgs accepts flags before or after the username, so
// `nook user add andrey --admin` and `nook user add --admin andrey` both work.
func parseUserArgs(fs *flag.FlagSet, args []string) (string, error) {
	var flags []string
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		name := strings.TrimLeft(arg, "-")
		name, _, hasValue := strings.Cut(name, "=")
		flags = append(flags, arg)
		if hasValue || boolFlag(fs, name) {
			continue
		}
		if i+1 >= len(args) {
			return "", fmt.Errorf("missing value for --%s", name)
		}
		i++
		flags = append(flags, args[i])
	}
	if err := fs.Parse(flags); err != nil {
		return "", err
	}
	if len(positional) != 1 || positional[0] == "" {
		return "", errors.New("usage: nook user add <username> [--admin] | nook user password <username>")
	}
	return positional[0], nil
}

func boolFlag(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(name)
	if f == nil {
		return false
	}
	type isBool interface{ IsBoolFlag() bool }
	bf, ok := f.Value.(isBool)
	return ok && bf.IsBoolFlag()
}

func passwordFrom(flagged string) (string, error) {
	if flagged != "" {
		return flagged, nil
	}
	if env := os.Getenv("NOOK_PASSWORD"); env != "" {
		return env, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("set NOOK_PASSWORD or pass --password")
	}
	fmt.Fprint(os.Stderr, "Password: ")
	buf, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

func cliUserErr(err error) error {
	if err == nil {
		return nil
	}
	var fe *auth.FieldError
	if errors.As(err, &fe) {
		return fmt.Errorf("invalid %s", fe.Field)
	}
	if errors.Is(err, store.ErrConflict) {
		return errors.New("username already exists")
	}
	if errors.Is(err, store.ErrNotFound) {
		return errors.New("user not found")
	}
	return err
}
