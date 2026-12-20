# reach

reach tells whether web services answer, and times the four steps of each request: DNS, TCP, TLS and HTTP. When a service is down, it shows the step where the request broke and why.

```text
$ reach example.com go.dev nope.invalid localhost:9 https://expired.badssl.com
22:42:18  UP    https://example.com           200  dns 1ms  tcp 9ms  tls 44ms  http 14ms
22:42:18  UP    https://go.dev                200  dns 1ms  tcp 10ms  tls 32ms  http 151ms
22:42:18  DOWN  https://nope.invalid          dns: no such host
22:42:18  DOWN  https://localhost:9           tcp: connect: connection refused
22:42:18  DOWN  https://expired.badssl.com    tls: x509: certificate has expired or is not yet valid: current time 2026-12-20T22:42:19+01:00 is after 2015-04-12T23:59:59Z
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
- Every check opens its own connection, so no step is skipped by reusing one.
- Ctrl-C stops every check in flight.

With `-json`:

```json
{"checked_at":"2026-12-20T22:42:19.04236915+01:00","failed_step":"","ms":{"dns":1,"http":14,"tcp":5,"tls":28},"reason":"","status_code":200,"up":true,"url":"https://example.com"}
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
- It connects directly, ignoring proxy settings, and speaks HTTP/1.1.
- It tries a server's addresses one after another, so an address that never answers uses up the time limit.
- With `-watch`, the exit code is 0 whatever is down: only the printed lines tell.

## How it's built

```text
main.go         the flags, the wiring and the exit code
round.go        checks every target concurrently, finds what changed
target.go       turns an argument into a URL
check/
  check.go      Step, and the Checker that runs the steps in order and times them
  dns.go        DNSLookup: the server's addresses from its name
  tcp.go        TCPConnect: a connection to one of them
  tls.go        TLSHandshake: encryption over that connection
  http.go       HTTPRequest: a GET, and the status of the answer
report/
  report.go     Text for people, JSON lines for other programs
```

Each step is a type with three methods: `Name`, `Needed` and `Run`. The steps share an `Attempt`, where each one reads what the earlier ones found and adds its own part. A new kind of check, such as failing when a certificate expires within 14 days, is a new type in `check/` and one more entry in the list that `run` passes to `check.NewChecker`. The `Checker` itself doesn't change.

## Development

```sh
go vet ./...
go test -race ./...
go test -run '^$' -fuzz FuzzParseTarget -fuzztime 30s
```

## License

[MIT](LICENSE)
