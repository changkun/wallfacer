// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/otel"
	"latere.ai/x/topos/models"
	"latere.ai/x/topos/models/dialect"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// connection is a model with its address, its key and its figures.
type connection struct {
	models.Connection
	figures models.Entry
	shown   string // the name of the model in the console
}

var errNoKey = errors.New("the agent of Wallfacer needs an API key: add one in Settings › Models")

// asks is how long an address may take to say what it has.
const asks = 15 * time.Second

// connect finds the address, the key and the figures of a model, which is named with its
// account in front: anthropic/claude-opus-5-6, openai/gpt-6.2-sol, or
// latere/anthropic/claude-opus-5.6. Without an account it is of the first one that has a key,
// and without any name it is the default model of that.
func connect(ctx context.Context, name string, environ []string) (connection, error) {
	word, model, _ := strings.Cut(name, "/")
	door, ok := harness.DoorOf(word)
	if !ok {
		model = name
		word = harness.FirstDoor(func(key string) bool { return valueOf(environ, key) != "" })
		if door, ok = harness.DoorOf(word); !ok {
			return connection{}, errNoKey
		}
	}
	key := valueOf(environ, door.Key)
	if key == "" {
		return connection{}, errNoKey
	}
	ctx, end := context.WithTimeout(ctx, asks)
	defer end()
	client, base := otel.HTTPClient(), baseOf(cmp.Or(valueOf(environ, door.Address), door.Usual))
	var doors models.Doors
	if base != baseOf(door.Usual) || door.Many {
		var err error
		if doors, err = dialect.Discover(ctx, client, base); err != nil {
			return connection{}, fmt.Errorf("%s does not answer: %w", base, err)
		}
	}
	model, err := choose(ctx, client, door, doors, base, key, model)
	if err != nil {
		return connection{}, err
	}
	catalog, err := models.Embedded()
	if err != nil {
		return connection{}, err
	}
	known := catalog.Overlay(model, models.Entry{Family: door.Family})
	if known.Family == "" || known.Family == models.FamilyOther { // asked in the form of OpenAI
		known.Family = models.FamilyOpenAI
	}
	c := models.Connection{BaseURL: base, Model: model, Family: known.Family, Dialect: known.Dialect, Credential: key}
	c.BaseURL = doors.Door(base, c.EffectiveDialect())
	var served models.Entry
	if len(doors) > 0 {
		served, _ = dialect.Served(ctx, client, c) // without them it goes on with what is known
	}
	return connection{Connection: c, figures: figuresOf(catalog, model, known, served), shown: model}, nil
}

// choose returns the model for a name that leaves it open: none at all, or a kind such as
// anthropic/claude-haiku. Only an address that lists its models can say what that is.
func choose(ctx context.Context, client *http.Client, door harness.Door, doors models.Doors, base, key, name string) (string, error) {
	kind, version := harness.KindOf(name)
	if !door.Many {
		if name == "" {
			return harness.DefaultOf(door), nil
		}
		return name, nil
	}
	if len(version) > 0 {
		return name, nil
	}
	names, err := offered(ctx, client, doors, base, key)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", errors.New("this key may use no model: choose some for it where it was made")
	}
	if slices.Contains(names, name) {
		return name, nil
	}
	return cmp.Or(harness.NewestOf(kind, names), harness.Newest(names)), nil
}

// baseOf returns an address without the version at its end, which Topos adds itself. Settings
// have it with and without.
func baseOf(address string) string {
	return strings.TrimSuffix(strings.TrimRight(address, "/"), "/v1")
}

// Offered returns the names of the models that a key may use at an address that has those of
// several makers.
func Offered(ctx context.Context, address, key string) ([]string, error) {
	ctx, end := context.WithTimeout(ctx, asks)
	defer end()
	client, base := otel.HTTPClient(), baseOf(address)
	doors, err := dialect.Discover(ctx, client, base)
	if err != nil {
		return nil, err
	}
	return offered(ctx, client, doors, base, key)
}

func offered(ctx context.Context, client *http.Client, doors models.Doors, base, key string) ([]string, error) {
	at := cmp.Or(doors["openai"], base) + "/v1/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ask for the models: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("the key was refused (%s)", resp.Status)
	default:
		return nil, fmt.Errorf("ask for the models: %s", resp.Status)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.UnmarshalRead(io.LimitReader(resp.Body, 8<<20), &list, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("read the models: %w", err)
	}
	names := make([]string, 0, len(list.Data))
	for _, m := range list.Data {
		names = append(names, m.ID)
	}
	return names, nil
}

// figuresOf returns how much a model can read and write. The address knows best, then the
// list of Topos, then what an older model of the same kind can do. A price is never that of
// another model.
func figuresOf(catalog models.Catalog, model string, known, served models.Entry) models.Entry {
	e := catalog.Overlay(model, known, served)
	if e.InputWindow > 0 && e.MaxOutputTokens > 0 {
		return e
	}
	like := models.Entry{InputWindow: 200_000, MaxOutputTokens: 32_000}
	best := []int(nil)
	kind, _ := harness.KindOf(model)
	for _, other := range catalog.Models {
		if of, version := harness.KindOf(other.Name); of == kind && other.InputWindow > 0 && other.MaxOutputTokens > 0 && slices.Compare(version, best) > 0 {
			like, best = other, version
		}
	}
	e.InputWindow = cmp.Or(e.InputWindow, like.InputWindow)
	e.MaxOutputTokens = cmp.Or(e.MaxOutputTokens, like.MaxOutputTokens)
	e.Supports = models.Supports{
		Thinking: e.Supports.Thinking || like.Supports.Thinking, Effort: e.Supports.Effort || like.Supports.Effort,
		Images: e.Supports.Images || like.Supports.Images, ParallelTools: e.Supports.ParallelTools || like.Supports.ParallelTools,
	}
	return e
}

// valueOf returns a variable of an environment. The last one of a name counts.
func valueOf(environ []string, name string) string {
	value := ""
	for _, variable := range environ {
		if n, v, ok := strings.Cut(variable, "="); ok && n == name {
			value = v
		}
	}
	return value
}

// withoutKeys returns the environment for the commands of the agent. Its key is not for them:
// it would be in the conversation of an agent that prints its environment.
func withoutKeys(environ []string) []string {
	keys := harness.BuiltInKeys()
	return slices.DeleteFunc(slices.Clone(environ), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains(keys, name)
	})
}
