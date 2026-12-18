# Isolate student code execution in a dedicated code_handler service

We run untrusted student code and unit tests (`go run`/`go test` and `python`/`pytest`) in a separate `code_handler` container rather than executing subprocesses directly from the main backend. Separating execution keeps database credentials, JWT signing keys, and SMTP secrets out of the container that runs student submissions, and isolates heavy language toolchains (Go and Python/pytest) from the main API image.

## Considered Options

- **In-process execution from the main backend**: avoids an extra container and HTTP hop, but exposes backend secrets and runtime stability directly to arbitrary student code.
- **Third-party remote judge API**: removes local toolchain maintenance, but introduces external cost, latency, and vendor lock-in for an academic platform.

## Consequences

- The main backend communicates with `code_handler` over HTTP using a shared `X-Auth-Token` secret and base64+URI-encoded source payloads.
- Adding a new programming language only requires updating the `code_handler` image and endpoints without bloating the main API container.
