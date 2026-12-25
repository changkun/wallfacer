// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package envconfig reads and writes the settings file, ~/.wallfacer/.env: the
// credentials, the models, the harness of each activity and the limits.
//
// [Parse] reads the file into a [Config]. [Update] changes the settings that an
// [Updates] names and leaves the others, the comments and the unknown lines as
// they are; the file is replaced as a whole, so a reader never sees half of it.
//
// A new setting needs a field in Config and one in Updates, a case in Parse and
// its key in knownKeys. It is described in docs/guide/configuration.md.
package envconfig
