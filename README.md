# reach

reach tells whether web services answer, and times the four steps of each request: DNS, TCP, TLS and HTTP. When a service is down, it shows the step where the request broke and why.

```text
$ reach example.com go.dev nope.invalid localhost:9 https://expired.badssl.com
15:52:23  UP    https://example.com           dns 1ms  tcp 8ms  tls 27ms  http 200 in 13ms
15:52:23  UP    https://go.dev                dns 1ms  tcp 12ms  tls 21ms  http 200 in 137ms
15:52:23  DOWN  https://nope.invalid          dns: no such host
15:52:23  DOWN  https://localhost:9           tcp: connect: connection refused
15:52:23  DOWN  https://expired.badssl.com    tls: x509: certificate has expired or is not yet valid: current time 2026-12-20T15:52:24+01:00 is after 2015-04-12T23:59:59Z
```

It uses only Go's standard library.

## Install

```sh
go install github.com/mteq-pro/reach@latest
```

## Usage

```text
reach [-timeout 5s] [-workers 8] [-watch 30s] [-json] url...
```

| Flag | Default | What it does |
|---|---|---|
| `-timeout` | `5s` | time limit for each check |
| `-workers` | `8` | checks running at the same time |
| `-watch` | off | check again at this interval, print only what changed, run until Ctrl-C |
| `-json` | off | print one JSON object per line |

- A URL without a scheme means https: `example.com` is `https://example.com`.
- A 5xx answer counts as down. A 404 or a redirect counts as up, because the server answered. Redirects aren't followed.
- Every check opens a new connection, so each step is timed rather than skipped on a reused connection.
- Ctrl-C stops every check in flight.

With `-json`:

```json
{"at":"2026-12-20T19:52:07.941148918+01:00","failed":"","ms":{"dns":0,"http":16,"tcp":6,"tls":29},"reason":"","status":200,"up":true,"url":"https://example.com"}
```

## Exit codes

| Code | Meaning |
|---|---|
| 0 | every service is up, or `-watch` was stopped with Ctrl-C |
| 1 | at least one service is down |
| 2 | a usage error, or stopped with Ctrl-C before the end |

## Limits

- One GET per check, with no retries, so one dropped packet can read as a failure.
- It tells whether a service answers, not whether it works: a page that answers 200 with an error message counts as up.
- DNS times often come from a local cache.
- Behind a proxy set in `HTTPS_PROXY`, the TCP step times the connection to the proxy.
- With `-watch`, the exit code is 0 whatever is down: only the printed lines tell.

## Development

```sh
go vet ./...
go test -race ./...
go test -run '^$' -fuzz FuzzParseTarget -fuzztime 30s
```

## License

[MIT](LICENSE)
