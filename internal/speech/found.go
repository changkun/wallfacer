// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// A Model is a file that whisper-cli can use.
//
//ts:export SpeechModel
type Model struct {
	Path string `json:"path"`
	Name string `json:"name"` // as whisper.cpp calls it: "large-v3-turbo"
	Size int64  `json:"size"` // bytes
}

// Found is what there is for whisper-cli on this computer. Program is empty when it is
// not on the path.
func Found(settings Settings) (program string, models []Model) {
	program, err := exec.LookPath(ProgramName)
	if err != nil {
		program = "" // which it also is for one that is found in the folder of the server
	}
	seen := map[string]bool{}
	models = []Model{}
	for _, dir := range modelFolders(cmp.Or(settings.Program, program)) {
		files, _ := filepath.Glob(filepath.Join(dir, "ggml-*.bin")) // an error means a "[" in the name of a folder
		for _, file := range files {
			target, err := filepath.EvalSymlinks(file)
			if err != nil || seen[target] {
				continue
			}
			seen[target] = true
			info, err := os.Stat(file)
			name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), "ggml-"), ".bin")
			if err != nil || !info.Mode().IsRegular() || isHelper(name) {
				continue
			}
			models = append(models, Model{Path: file, Name: name, Size: info.Size()})
		}
	}
	slices.SortStableFunc(models, func(a, b Model) int { return cmp.Compare(a.Name, b.Name) })
	return program, models
}

// isHelper reports whether a model does something else than to write down: it finds
// voices, or is a part of another one.
func isHelper(name string) bool {
	return strings.Contains(name, "silero") || strings.Contains(name, "vad") || strings.Contains(name, "encoder")
}

// modelFolders are the folders where the models of whisper.cpp usually are.
func modelFolders(program string) []string {
	var dirs []string
	if program != "" {
		places := []string{program}
		if target, err := filepath.EvalSymlinks(program); err == nil && target != program {
			places = append(places, target)
		}
		for _, p := range places {
			bin := filepath.Dir(p)
			dirs = append(dirs,
				filepath.Join(bin, "..", "share", "whisper.cpp"),
				filepath.Join(bin, "..", "share", "whisper-cpp"), // as Homebrew called it before
				filepath.Join(bin, "models"),
				filepath.Join(bin, "..", "..", "models"), // of build/bin/whisper-cli
			)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".cache", "whisper.cpp"), filepath.Join(home, "whisper.cpp", "models"))
	}
	return dirs
}
