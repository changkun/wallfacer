# Sandbox Proxy Identity

This page explains a small proxy in the server, through which an agent in a sandbox elsewhere could reach a model provider without holding the provider's key, and what a caller has to present. Agents of Wallfacer run as processes on the server's own computer and do not use it. No part of this repository creates the token that it asks for.

A sandbox runs code that nobody has checked, so a provider key inside it could be taken. The proxy keeps the key. The sandbox sends its model requests to the proxy with a token of its own, the proxy checks the token, puts the real key in its place, and passes the request on. The answer is streamed back.

## What is passed on

The routes are `/internal/sandbox-proxy/llm/anthropic/…` and `/internal/sandbox-proxy/llm/openai/…`. What follows is the path at the provider. Only the requests that ask a model for something are passed on: messages and token counts for Anthropic; chat completions, responses, embeddings and the list of models for OpenAI. Everything else gets 404, so the key cannot be used to upload files, start a training or read the account.

The code is `internal/handler/sandbox_proxy.go`.

## What the caller presents

A bearer token signed by the sign-in service of the sandbox, with two claims:

- the audience `wallfacer-sandbox-proxy`, so that a token made for another service opens nothing here;
- the scope `llm:proxy`.

The token names the person for whom the sandbox works. The proxy does not read that name yet: all callers share one key per provider.

## What it answers

The checks run in this order, and each one that fails ends the request:

| Situation | Answer |
|---|---|
| Neither `ANTHROPIC_API_KEY` nor `OPENAI_API_KEY` is in the environment of the server | 503 |
| `SANDBOX_PROXY_AUTH_URL` is not set, so tokens cannot be checked | 503 |
| No bearer token, or one that is expired or badly signed | 401 |
| Another audience, or the scope is missing | 403 |
| A path that is not passed on | 404 |
| The key of this provider is missing | 503 |

A proxy that cannot check a caller refuses everyone. The provider keys are read from the environment only, not from the env file. `SANDBOX_PROXY_AUTH_URL` is the address of the service whose signatures count; `SANDBOX_PROXY_AUTH_JWKS_URL` and `SANDBOX_PROXY_AUTH_ISSUER` replace what follows from it.

The [check of the server key](auth-and-identity.md#two-credentials) comes before all of these. On a server with a key, which every local server is, the token of a sandbox is not that key and the request gets 401. The proxy can therefore be used only in cloud mode without a server key.
