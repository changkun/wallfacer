// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"fmt"
	"path/filepath"
	"testing/fstest"
)

// processVar has the folder of a server that this test binary is to be, for the tests of
// what is left when the process of a server ends.
const processVar = "WALLFACER_EDGE_TEST_SERVER"

// What such a server prints, each before a value.
const (
	servesAt = "serves at "
	endedBy  = "ended by "
)

func serveAsProcess(dir string) int {
	console := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}
	sc, err := Start(dir, ServerConfig{
		LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: filepath.Join(dir, ".env"),
	}, console, fstest.MapFS{})
	if err == nil {
		fmt.Println(servesAt + sc.URL)
		err = sc.Serve()
	}
	if err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Println(endedBy + context.Cause(sc.Ctx).Error())
	return 0
}
