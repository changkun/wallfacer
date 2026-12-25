# Sign-in and Identity

This page explains who may send a request to the server, how a person signs in, what a sign-in adds, and what changes in cloud mode. The order of all checks is in [API and Transport](api-and-transport.md#the-way-of-a-request); what the environment variables mean to a user is in the [configuration guide](../guide/configuration.md#sign-in-and-cloud-oidc).

Wallfacer works without an account. A plain `wallfacer run` belongs to the one person at the computer, and signing in adds what needs a second party: comments shared between computers, pull requests on GitHub, and a name on tasks and events.

## Two credentials

A request can carry two different things, and they answer different questions.

- The **server key** says that the caller may use this server. It is `WALLFACER_SERVER_API_KEY`, sent as `Authorization: Bearer <key>`. It names nobody.
- An **identity** says who the caller is. It comes from latere.ai, the service that holds the accounts, either as the encrypted session cookie of a browser or as a signed token (a JWT) in the same header. `auth.PrincipalFromContext` returns it to a handler, and nothing for an anonymous caller.

A local server always has a key. When none is configured it generates one at the first start and keeps it in `~/.wallfacer/server-api-key`, outside the env file, because agents receive the env file. The console gets the key inside its page, and the page holds it only for a caller on the same computer or one who already presents the key. A streaming route, an image or a download may carry the key as `?token=`, because a browser opens these without a way to set a header. An artifact is opened by a [ticket](api-and-transport.md#artifacts) instead, because the page in it must not learn the key.

An identity stands in for the key in two cases: from the same computer, and from anywhere in cloud mode. A signed-in person on another computer therefore still needs the key of a local server, since that server does not decide by account who may use it.

Some requests need neither: the console and its files, `/metrics`, and, from the same computer, `/login` and `/callback`. On a local server, signing out needs one of the two, because it signs the whole computer out. A sign-out that starts at latere.ai is announced through `/logout/notify` in a hidden frame, which can present neither, so a local server answers it 401 and its session stays until it is ended here. In cloud mode the sign-in and both ways to sign out are open to every computer.

A request from another site is refused before all this: a changing request whose `Origin` or `Referer` names another host gets an error. A request without both headers, as from a script, passes.

## Signing in

There are three ways, and all of them end with a token in the same file, `latere/token.json` in the configuration folder of the user (`~/Library/Application Support` on macOS, `~/.config` on Linux). The `latere` command line uses the same file, so one sign-in serves all programs of a computer, and signing out in the console removes it for all of them.

| Way | Where | How it works |
|---|---|---|
| Code | the console of a local server | The console shows a short code, the person confirms it at latere.ai, and the server asks there until the answer comes. `internal/handler/device_auth.go` |
| Redirect | the console in cloud mode, or when codes are not available | The browser goes to `/login`, on to latere.ai and back to `/callback`. `internal/handler/login.go` |
| Command | `wallfacer auth login` | The same code, in the terminal. `internal/cli/auth.go` |

Only one code sign-in runs at a time; a second one ends the first. The poll that sees the sign-in finished also sets the session cookie, because the request that started it was answered long before. After a redirect, the token reaches the file through the session token bridge, a middleware in `internal/edge/coordination.go` that copies the token of a session there whenever it has changed.

Sign-in needs no setup. Every `AUTH_*` variable has a default that names latere.ai and a public client without a secret (`resolveAuthConfig` in `internal/edge/signin.go`). The key that encrypts the session cookie is generated once and kept in `~/.wallfacer/cookie-key`, so sessions outlive a restart.

The redirect can only come back to an address that latere.ai knows, `http://localhost:<port>/callback` for the port that was asked for. When that port is taken, the server listens on a free one and the redirect would reach whatever program holds the first. `switchOffStrayRedirect` then switches this way off: `/login` and the switch of organization answer `redirect_sign_in_unavailable`, and `/api/config` says so to the console. The code works on any port. A redirect address that was configured is trusted as it is.

## Which tokens are accepted

A token opens the API only when latere.ai signed it for this server, that is, when its audience is `AUTH_AUDIENCE` (by default the client id). The token of a sign-in is made out to latere.ai alone and opens nothing here. A program that wants to call the server exchanges it at latere.ai for an actor token, one that is made out to the server and names the same person. This keeps a token that leaks from one service useless at the others.

A token that is missing, expired or made out to someone else does not cause an error by itself. The request goes on as anonymous and is stopped by the key check or by a route that needs a person. When a request carries both a session and a token, the token counts.

## What a signed-in person sees

Whether an account is used or not decides what a request sees, in cloud mode and in a local server alike:

| Caller | Workspaces and tasks |
|---|---|
| anonymous | all |
| signed in, no organization chosen | their own, and those without an owner |
| signed in to an organization | those of the organization only |

The rules stand in `internal/workspace/groups.go` for workspaces and in `internal/store/principal.go` for tasks. The limits of this filter are in [Data and Storage](data-and-storage.md#tenant-filtering). The address of a request names its workspace. `Handler.InWorkspace` (`internal/handler/scope.go`) resolves it, and answers 404 `workspace_not_found` for a workspace that is not there and for one that the person may not see, with the same words. After a switch of organization the console therefore opens the first workspace of the new one.

New tasks and workspaces carry the person and the organization (`created_by`, `org_id`). Every event carries the person who caused it and whether it was a user or a service (`actor_sub`, `actor_type`); both are empty for the runner and for a caller who has only the server key.

To switch the organization, the server checks that the person is a member, ends the session, and returns the address of a new sign-in for that organization (`internal/handler/orgs.go`).

A few routes refuse an anonymous caller although the server is local. Reading and writing spec comments needs a person, since the server keeps the comments it fetched with the last sign-in and must not show them to a browser that is signed out. Rebuilding the search index needs a platform administrator. Both are marked in the table in `internal/edge/endpoints.go`.

## GitHub

The connection to GitHub is apart from every sign-in. It belongs to the person at the computer, and `github.Connection` holds it.

- **Connecting** uses GitHub's device flow. `Connect` gets a code, the person enters it on GitHub, and `Status` finds out that they did, as often as GitHub allows it to be asked. The flow needs the client ID of a GitHub App and no secret. The app comes from the settings each time it is needed (`connectGitHub` in `internal/edge/signin.go`), so a change needs no restart. A connection counts only for the app and the server that it was made with.
- **The tokens** are valid for some hours. A request that finds them ended renews them. Each renewal ends the pair before it, so it happens once at a time, and the new pair is kept before it is used. When a second server on the same computer has renewed them, the pair that it kept is read instead.
- **Where they are kept** is up to `envconfig.Secret`: in the keyring or in `~/.wallfacer/github.secret`, wherever the person keeps the keys of the model providers. They are not in the settings file, because its values reach the environment of every agent.
- **Which repository** a folder belongs to follows from its remote. `Connection.Repo` accepts only remotes on the GitHub of the connection.

A failed request has one meaning (`internal/github/errors.go`), and `failGitHub` in `internal/handler/github.go` gives each its sentence. `internal/github/githubtest` is a GitHub for tests.

## Coordination

People who work on the same repository can comment on each other's specs from their own computers. A central server, the coordinator, passes the comments on. A local server holds one outgoing WebSocket connection to it.

- `WALLFACER_COORDINATION_URL` names the coordinator. There is no default, because the server presents a token of the person to whatever answers there. Without the variable nothing is dialed and no token is asked for; `GET /api/coordination/status` answers with the state `no-server`, and the console names the variable below a spec.
- With a coordinator, the connection is on by default for a signed-in person. `WALLFACER_COORDINATION=0` changes the default, and a choice made in the console is kept in `~/.wallfacer/coordination-opt-in` and wins. Without a sign-in nothing is ever sent.
- The server tells the coordinator a random id of the installation, its version and the Git remotes of the open workspaces, in the form `host/owner/repo`. Local paths stay on the computer. A folder without a remote takes no part.
- It presents an actor token and renews the sign-in when it has expired.
- Comments are kept by the coordinator only. It stamps the author from the token, and passes a comment on within the same organization, or, for a person without one, between that person's own computers.
- While the connection is down, writing a comment fails with an error that tells the person to try again.
- Signing out removes the token, and the connection ends.

`internal/coordinator/client` is the local end, `internal/coordinator` the central one, and `internal/handler/commentrelay.go` stands between the connection and the console.

The coordinator is what `wallfacer web` runs (`internal/server/web.go`). Beside `/api/coordination/ws` the server has the probes and one page at `/` that names the address to connect to; it has no console, no sign-in of its own and none of the task API. It checks the token of a connection like the API of `wallfacer run` does, against the audience in `AUTH_AUDIENCE`, else `AUTH_CLIENT_ID`, else `wallfacer`, which is what a local server asks for by default. An audience is always required, because a token that was made out to another service would otherwise open the comments of its owner. It keeps comments in PostgreSQL when `WALLFACER_DATABASE_URL` is set. Without it, or when the database cannot be reached at the start, it keeps them in memory, where a restart loses them, and logs an error. `WALLFACER_DATABASE_POOL_URL` can name a connection pooler for the queries; migrations always use the direct address, because they hold a lock on one connection.

## Cloud mode

`WALLFACER_CLOUD=true` (or `1`, `yes`) makes `wallfacer run` a server for several people. Any other value leaves it off. Tasks run in the same way in both modes. What changes:

- An anonymous browser that opens a page is sent to the sign-in and comes back to that page afterwards.
- An identity is enough from any computer.
- No server key is generated. One that is configured stays valid for scripts, which then see the tasks of everybody. Without a key only a signed-in person reaches the API. `GET /api/debug/health` is then open, because a health check has nothing it could present.
- The sign-in with a code and the folder chooser of the operating system are off.
- Writing to the agent of a task needs a signed-in person.

The token file described above belongs to one person, so a server in cloud mode neither reads nor writes it. It has no connection to GitHub and none to the coordinator, because each of them belongs to one person; the console shows no comments on specs.

The sign-in is built for latere.ai through `latere.ai/x/pkg/authkit`. Another OpenID Connect provider does not work, because the cookie format, the list of organizations and the sign-out are specific to it.

The server also holds a proxy for sandboxes in the cloud, which [Sandbox Proxy Identity](service-identity.md) describes.

## People and organizations

`internal/server` is the part of a server on which people meet: they sign in, belong to organizations, and connect their computers. The [spec](../../specs/cloud/local-edge-and-server.md) has the reasons. The packages stand by themselves. No command mounts them yet, so `wallfacer web` has no sign-in, and nothing above changes because of them.

| Package | Does |
|---|---|
| `internal/signin` | signs a person in with another service and says who they are |
| `internal/server/directory` | keeps people, sessions, organizations, invitations and computers, in PostgreSQL or in memory |
| `internal/server` | the routes and cookies over both |
| `internal/failure` | answers a failed request with a code, a sentence and the cause |

### Services

`signin.Provider` has two methods. `Address` is where the browser goes, and `Finish` reads what it brings back. Between the two stands an `Attempt`: the state, the nonce and the PKCE verifier. The server keeps it in a cookie for ten minutes and removes it when the browser comes back, so an answer counts once and only in the browser that asked.

- **OpenID Connect** (`oidc.go`) reads the discovery document and checks the signature, issuer, audience, end and nonce of the ID token. It asks for `openid profile email`. The access token may be opaque; it is used only where the ID token has no name, to ask for the person. Google is this one with its address filled in.
- **GitHub** (`github.go`) has no ID token. The person is read from `GET /user`, and the subject is the number of the account, because a login name can go to somebody else. No scope is asked for. A GitHub App therefore works like an OAuth app, and the email address is there only when the account shows it.

The tokens of a service are dropped as soon as the person is known. Access to repositories is no part of a sign-in.

A person is the pair of issuer and subject. Two accounts with the same email address are two people, because a service that does not check addresses would otherwise let one take the place of the other. Somebody who is signed in can add a second account to their own.

### Sessions and rights

- A session is a random id in the cookie `wallfacer_session`. The table has its hash only. It lasts 30 days from its last use. Over TLS the cookies are `Secure` and have the prefix `__Host-`, so that no other server of the domain can set them.
- The open organization is a field of the person, not of the session or of a token. Going to another one needs no new sign-in.
- The membership is read for each request. Somebody who was removed gets 404 at the next one, the same as for an organization that does not exist.
- An organization always has an owner. The last one can neither leave nor become a member. PostgreSQL runs each change as a serializable transaction and repeats it after a conflict, so that two owners who leave at the same moment do not both succeed.
- A request that changes something is refused when it comes from a page of another site (`http.CrossOriginProtection`). The page to return to after a sign-in has to be a path of this server.

### Computers

A computer proves itself with a token of this server, so that comments do not depend on the service somebody signed in with.

1. `POST /api/edge/join` gives a code, the address where it is confirmed, and a secret. They last ten minutes.
2. A signed-in person opens the address, compares the code, chooses an organization and confirms.
3. `POST /api/edge/token` with the secret gives the token, once.

`Server.Edge` reads the token of a request. The person has to be a member of that organization still; otherwise the token is worth nothing. `Coordinator.Serve` takes a connection together with a function that says whether its person may still take part, asks it before each message and at each ping, and ends the connection when the answer is no.

### Trying it

`internal/signin/signintest` has a stand-in for an OpenID Connect service and one for GitHub. They hold the server to the standard: a code works once, for its client and callback, and with its verifier. Both can be told who signs in next, and the first can be told to forge a claim. The tests of `directory` run in memory and, with `WALLFACER_TEST_DATABASE_URL`, against PostgreSQL.
