# reach

reach tells whether web services answer, and times the four steps of each request: DNS, TCP, TLS and HTTP. When a service is down, it shows the step where the request broke and why.

```text
$ reach example.com go.dev nope.invalid localhost:9 https://expired.badssl.com
21:48:53  UP    https://example.com           200  dns 11ms  tcp 9ms  tls 53ms  http 14ms
21:48:53  UP    https://go.dev                200  dns 16ms  tcp 10ms  tls 38ms  http 155ms
21:48:53  DOWN  https://nope.invalid          dns: no such host
21:48:53  DOWN  https://localhost:9           tcp: connect: connection refused
21:48:53  DOWN  https://expired.badssl.com    tls: x509: certificate has expired or is not yet valid: current time 2026-12-21T21:48:53+01:00 is after 2015-04-12T23:59:59Z
```

It uses only Go's standard library. Each check is an ordinary request from Go's HTTP client, and reach watches it with `net/http/httptrace` to time the steps and name the one that failed.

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
| `-watch` | off | check again this long after each round, print only what changed, run until Ctrl-C |
| `-json` | off | print one JSON object per line |

- A URL without a scheme means https: `example.com` is `https://example.com`.
- A 5xx answer counts as down. A 404 or a redirect counts as up, because the server answered. Redirects aren't followed.
- A URL with a user or password is refused: other users of the machine can read a command line.
- Every check opens its own connection, so no step is skipped by reusing one.
- Ctrl-C stops every check in flight.

With `-json`:

```json
{"url":"https://example.com","checked_at":"2026-12-21T21:48:53.649749113+01:00","up":true,"status_code":200,"ms":{"dns":1,"http":14,"tcp":9,"tls":61},"failed_step":"","reason":""}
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
- It connects directly, ignoring proxy settings.
- Redirects aren't followed, so `http://example.com` can be up while its `https://` address is broken: check the address people use.
- With `-watch`, the exit code is 0 whatever is down: only the printed lines tell.

## How it's built

```text
main.go         the flags, the wiring and the exit code
round.go        checks every target concurrently, finds what changed
target.go       turns an argument into a URL
check/
  check.go      Checker: one GET with Go's HTTP client, and why it failed
  steps.go      the clock that times DNS, TCP, TLS and HTTP from the client's trace
report/
  report.go     Text for people, JSON lines for other programs
```

reach doesn't dial, encrypt or speak HTTP itself: Go's client does, with its dual-stack fallback, HTTP/2 and limits. The `check` package only listens to the hooks the client calls at each step (`DNSStart`, `ConnectDone`, `TLSHandshakeDone`, `GotFirstResponseByte`...), records when each step started and ended, and names the first one that started and never ended.

The first version wrote the four steps by hand, behind a `Step` interface. It tried a server's addresses one after another, so an address that never answered used up the whole time limit, and it spoke only HTTP/1.1. The standard client already did both right.

## Development

```sh
go vet ./...
go test -race ./...
go test -run '^$' -fuzz FuzzParseTarget -fuzztime 30s
```

## License

[MIT](LICENSE)
