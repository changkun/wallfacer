// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
)

func TestChoice_Nobody(t *testing.T) {
	c, _ := newChoice(t)
	s, err := c.Settings()
	if want := (speech.Settings{By: speech.ByNobody, Keep: speech.KeepNot}); err != nil || s != want {
		t.Errorf("got %+v, %v, want %+v", s, err, want)
	}
	if _, _, err := c.Listener(); speech.ProblemOf(err) != speech.Nobody {
		t.Errorf("got %v", err)
	}
	change(t, c, func(s *speech.Settings) { s.By = speech.ByService })
	if _, _, err := c.Listener(); speech.ProblemOf(err) != speech.NoAddress {
		t.Errorf("without an address: %v", err)
	}
}

// TestChoice_Kept checks that a new start has what was chosen, and that sound which was
// left when the one before was stopped is gone.
func TestChoice_Kept(t *testing.T) {
	p := speechtest.Whisper(t, speechtest.Listens)
	dir := t.TempDir()
	file, sound, keeper := filepath.Join(dir, "recording.json"), filepath.Join(dir, "sound"), &speechtest.Keeper{}
	c := speech.New(file, keeper, sound)
	change(t, c, byProgram(p))
	k := key
	if err := c.SetService("https://speech.example.com/v1/", " whisper ", &k); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sound, "piece-1"), 0o700); err != nil {
		t.Fatal(err)
	}

	c = speech.New(file, keeper, sound)
	if s, err := c.Settings(); err != nil || s.By != speech.ByProgram || s.Model != p.Model {
		t.Errorf("got %+v, %v", s, err)
	}
	if s, err := c.Service(); err != nil || s != (speech.Service{Address: "https://speech.example.com", Model: "whisper", Key: key}) {
		t.Errorf("got %+v, %v", s, err)
	}
	if _, err := os.Stat(sound); !os.IsNotExist(err) {
		t.Errorf("the sound is still there: %v", err)
	}
	if raw, err := os.ReadFile(file); err != nil || strings.Contains(string(raw), key) || len(raw) == 0 {
		t.Errorf("the file has %s, %v", raw, err)
	}
}

func TestChoice_Refused(t *testing.T) {
	p := speechtest.Whisper(t, speechtest.Listens)
	c, _ := newChoice(t)
	change(t, c, byProgram(p))
	before, _ := c.Settings()
	for name, one := range map[string]struct {
		change func(*speech.Settings)
		want   error
	}{
		"by":                    {func(s *speech.Settings) { s.By = "somebody" }, speech.ErrChoice},
		"keep":                  {func(s *speech.Settings) { s.Keep = "for ever" }, speech.ErrChoice},
		"a program that is not": {func(s *speech.Settings) { s.Program = p.Path + "-not" }, speech.ErrProgram},
		"a folder":              {func(s *speech.Settings) { s.Program = filepath.Dir(p.Path) }, speech.ErrProgram},
		"a name alone":          {func(s *speech.Settings) { s.Program = "whisper-cli" }, speech.ErrProgram},
		"a model that is not":   {func(s *speech.Settings) { s.Model = p.Model + "-not" }, speech.ErrModel},
		"an option":             {func(s *speech.Settings) { s.Language = "--help" }, speech.ErrLanguage},
	} {
		if err := c.Change(one.change); !errors.Is(err, one.want) {
			t.Errorf("%s: got %v, want %v", name, err, one.want)
		}
	}
	if after, _ := c.Settings(); after != before {
		t.Errorf("the settings are now %+v", after)
	}
	// What is there now can be gone later.
	if err := os.Remove(p.Model); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Listener(); speech.ProblemOf(err) != speech.NoModel {
		t.Errorf("without the model: %v", err)
	}
	change(t, c, func(s *speech.Settings) { s.Program, s.Model = "", "" })
	t.Setenv("PATH", t.TempDir())
	if _, _, err := c.Listener(); speech.ProblemOf(err) != speech.NoProgram {
		t.Errorf("without the program: %v", err)
	}
}

func TestChoice_Address(t *testing.T) {
	for address, want := range map[string]string{
		"https://api.openai.com":                           "https://api.openai.com",
		" https://api.openai.com/v1/audio/transcriptions ": "https://api.openai.com",
		"https://speech.example.com/x/v1":                  "https://speech.example.com/x",
		"http://localhost:8080/":                           "http://localhost:8080",
		"http://127.0.0.1:8080/v1":                         "http://127.0.0.1:8080",
		"http://speech.example.com":                        "",
		"http://192.168.1.5:8080":                          "",
		"https://me:secret@speech.example.com":             "",
		"https://speech.example.com?key=1":                 "",
		"file:///etc/passwd":                               "",
		"speech.example.com":                               "",
		"https://":                                         "",
		"https://exa mple.com":                             "",
		"":                                                 "",
	} {
		c, _ := newChoice(t)
		err := c.SetService(address, "m", nil)
		s, _ := c.Service()
		if (want == "") != errors.Is(err, speech.ErrAddress) || s.Address != want {
			t.Errorf("%q: got %q, %v, want %q", address, s.Address, err, want)
		}
	}
	c, _ := newChoice(t)
	if err := c.SetService("https://speech.example.com", " ", nil); !errors.Is(err, speech.ErrNoModel) {
		t.Errorf("without a model: %v", err)
	}
}

// TestChoice_Key checks that a saved key goes to no other address than the one that it
// was given for.
func TestChoice_Key(t *testing.T) {
	c, _ := newChoice(t)
	set := func(address string, key *string, want string) {
		t.Helper()
		if err := c.SetService(address, "m", key); err != nil {
			t.Fatal(err)
		}
		if s, err := c.Service(); err != nil || s.Key != want {
			t.Errorf("the key is %q, %v, want %q", s.Key, err, want)
		}
	}
	k, none := key, ""
	set("https://speech.example.com", &k, key)
	set("https://speech.example.com/v1", nil, key)
	set("https://other.example.com", nil, "")
	set("https://other.example.com", &k, key)
	set("https://other.example.com", &none, "")

	change(t, c, func(s *speech.Settings) { s.By = speech.ByService })
	if err := c.ForgetService(); err != nil {
		t.Fatal(err)
	}
	s, err := c.Settings()
	if service, _ := c.Service(); err != nil || s.By != speech.ByNobody || service != (speech.Service{}) {
		t.Errorf("after it is forgotten: %+v, %+v, %v", s, service, err)
	}
}

func TestKeep(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	for keep, days := range map[speech.Keep]int{speech.KeepNot: 0, speech.KeepWeek: 7, speech.KeepMonth: 30} {
		if until := keep.Until(now); until == nil || !until.Equal(now.AddDate(0, 0, days)) {
			t.Errorf("%s: until %v", keep, until)
		}
	}
	if until := speech.KeepNote.Until(now); until != nil {
		t.Errorf("sound that stays with its note ends at %s", until)
	}
}

// TestFound checks that models are found where whisper.cpp and Homebrew have them, once
// each, and only those that write down.
func TestFound(t *testing.T) {
	root := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(home, ".cache", "whisper.cpp")) })
	put := func(parts ...string) string {
		t.Helper()
		path := filepath.Join(parts...)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("12345"), 0o700)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	program := put(root, "cellar", "bin", "whisper-cli")
	put(root, "cellar", "share", "whisper-cpp", "for-tests-ggml-tiny.bin")
	put(root, "cellar", "share", "whisper-cpp", "ggml-silero-v5.1.2.bin")
	put(root, "cellar", "share", "whisper-cpp", "ggml-base.en-encoder.bin")
	put(root, "cellar", "share", "whisper-cpp", "notes.txt")
	small := put(root, "cellar", "share", "whisper-cpp", "ggml-small.bin")
	medium := put(root, "cellar", "share", "whisper.cpp", "ggml-medium.bin")
	large := put(home, ".cache", "whisper.cpp", "ggml-large-v3-turbo.bin")

	names := func(models []speech.Model) (all []string) {
		for _, m := range models {
			all = append(all, m.Name)
		}
		return all
	}
	t.Setenv("PATH", t.TempDir())
	if path, models := speech.Found(speech.Settings{}); path != "" || !slices.Equal(names(models), []string{"large-v3-turbo"}) {
		t.Errorf("without a program: %q, %v", path, models)
	}
	_, models := speech.Found(speech.Settings{Program: program})
	want := []speech.Model{{Path: large, Name: "large-v3-turbo", Size: 5}, {Path: medium, Name: "medium", Size: 5}, {Path: small, Name: "small", Size: 5}}
	for i := range models {
		models[i].Path = filepath.Clean(models[i].Path)
	}
	if !slices.Equal(models, want) {
		t.Errorf("got %v, want %v", models, want)
	}
}
