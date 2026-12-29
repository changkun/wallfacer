---
title: "Typed Answers"
status: validated
depends_on: []
affects:
  - internal/apicontract/
  - internal/edge/endpoints.go
  - internal/handler/
  - scripts/gen-api-contract.go
  - frontend/src/api/
  - frontend/tests/answers.ts
  - frontend/tests/page.ts
  - docs/internals/api-and-transport.md
effort: large
created: 2026-12-28
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Typed Answers

The console says itself what the server answers: `api<WorkspaceState>('PUT', '/automation')` is a
claim that nothing checks. The types of the answers are generated from Go, but not which route
gives which. In v0.8.0 the switches of the automation claimed the state of a workspace and got the
switches alone. The stand-in for the server in the tests gave what the console claimed, so the
tests passed, and every press broke the page.

## Assumptions and limits

- **The handler is the only one that knows.** A list of routes with their types beside the
  handlers would be a second claim. It could be tested against the handlers, but the test needs
  the types out of the code, and with these the list is not needed.
- **The types can be read from the code.** A handler answers through one function that takes the
  value and reads its body with `decodeBody[T]`, itself or through a function that it hands `w` to. A trial
  on 2026-12-28 followed `w` through the 290 routes in 6 seconds: 222 have one type, 4 have
  several, 3 have one that says nothing (`any`), and 61 answer with no JSON. Nearly all of the
  61 are right: an empty answer, a stream, a file, a page.
- **An empty list is `null` in 139 places of the types**, because `httpjson.Write` writes a nil
  slice so. The console says `?? []` 195 times, and for 20 answers it claims by hand that no list
  in them is null (`Full<…>`). Only one list means something by it: the organizations of a person
  when the sign-in service did not name them.
- The console has about 240 calls and its tests more than a thousand stand-in answers. They cannot
  all change at once, so the old call works beside the new one until the last has moved.
- The console is loaded by phones. A table of all routes in it would cost some kilobytes for
  something that only the compiler needs.

## Design

### An empty list is a list

The answers and the streams write a nil slice as `[]` and a nil map as `{}`. One function does it,
`reply.JSON`, in place of `httpjson.Write`, so that the options of the answers are in one place.
Files keep the form that they have. The generated types say `T[]` where they said `T[] | null`,
and `Full` goes. A list that can be unknown is a pointer or is left out.

### The types come from the handlers

`make api-contract` loads the server with its types (`golang.org/x/tools/go/packages`) and reads
for each route in `apicontract.Routes` what its endpoint is given in `internal/edge`. From there it
follows the `http.ResponseWriter`:

| Found | Means |
|---|---|
| `reply.JSON(w, status, v)`, with a status that is not a failure | the type of `v` is an answer |
| `decodeBody[T]`, `decodeOptionalBody[T]` | the body is a `T`, and must or can be there |
| `fail`, `failWith` | nothing: failures have one form for all routes |
| `w.WriteHeader(204)` | the answer can be `null` |
| `w.Write`, `http.ServeContent`, a `Content-Type` that is set | the answer can be a text, and a route that gives nothing else is not in the file: a stream, a file, a page |
| a function that gets `w`, a function value, a type parameter | followed with what is given to it |

A call that is none of these is an error of the command that names the route and the place, and the
handler is written more plainly. The test that compares the generated files with the committed ones,
which exists, then finds every answer that has changed.

A field of a body can be left out when it is a pointer, a list, a map or a bool, or when its tag has
`omitzero`, which on a body says just that. The server for several people is read in the same way,
because the console calls its boards with the same functions.

What a route gives in several forms is written as a union. `ListTasks` with and without pages is
one of the four.

### The generated file

`frontend/src/api/routes.gen.ts` has types only, so nothing of it reaches the browser:

```ts
export interface Routes {
  'PUT /automation': { body: Partial<Automation>; answer: Automation };
  'GET /tasks/{id}': { answer: Task };
  'DELETE /tasks/{id}': { body?: { reason: string }; answer: null };
  'GET /api/config': { answer: ServerConfig };
}
```

The key is what the tests of the console write already: the method and the address, where an
address that does not begin with `/api/` is one in the open workspace. It is found by a search for the
address, in the console and in the contract.

### The call

```ts
const task = await call('GET /tasks/{id}', { id });
await call('PUT /automation', { body: { autotest: true } });
const page = await call('GET /tasks/{id}/events', { id, query: { after }, signal });
```

- The answer has the type of the route. Nobody can claim another one.
- The parts of the address in braces are asked for by name and encoded in one place. Today each
  call writes `encodeURIComponent` itself, or forgets it.
- `body` is asked for where the server reads one.
- The open workspace is put before the address by `call`, so `inWorkspace` is left for what is no
  call: the addresses of files and streams.

`request` stays for what gives no JSON. `api` goes with its last caller.

### The stand-in of the tests

`serve({...})` gets the same types: an answer for an address has to be one that the route gives.
An address in a test has its parts filled in, such as `GET /tasks/t1`, so the type compares the
parts one by one, and a part in braces takes any text. A test can leave the braces, for an answer
that holds for every task. An address that no route has is an error, so the generated file also
names the routes that give no JSON.

A test gives as much of an answer as it is about: a field can be left out at any depth, but what is
there has to be right. An answer that is meant to be broken, and one that is no JSON, is a
`Response`.

Two things are not found. A field too many in an object that is neither written in the call nor
declared with its type, because TypeScript does not look for one there. And what is missing: a
screen that reads a field that the test left out gets `undefined`, and the test has to notice.

## Not part of this

- The names in the query. The server ignores one that it does not know, so a wrong one is a fault
  that no type finds here. Reading them from the code is possible in the same way, and worth
  it when this has settled.
- What a stream sends. Its events have names and types of their own.

## Steps

1. Lists that are never null, on the server and in the generated types.
2. The reading of the code and `routes.gen.ts`. Handlers that answer with `any` or a map get a type.
3. `call`, and the console moves over folder by folder. Writes come first, whose answer goes into a
   store.
4. `serve` is typed. Stand-ins that were wrong are repaired, and so is what they hid.
5. `api` goes. `docs/internals/api-and-transport.md` and `CONTRIBUTING.md` say how a route is added.

## How it is checked

- A handler that is changed to answer with another type changes `routes.gen.ts`, and the console no
  longer compiles where it relies on the old one. Tried once by hand with `UpdateAutomation`, as it
  was in v0.8.0.
- Tests of the reading on small programs: a helper that gets `w`, a type parameter, a closure, a
  status that is a failure, an answer of type `any`, two types.
- `call` encodes the parts of an address, puts the workspace before it, and sends a body and a query.
- `frontend/tests/answers.test.ts` has a wrong answer of each kind, marked as an error that the
  compiler must find. One that it lets through is an error.
