# Contributing

Thanks for considering a contribution. Here's how to get started.

## Bugs

Open an issue. Include:

- What you expected to happen
- What actually happened
- Steps to reproduce
- Your environment (OS, Go version, LLM provider)

## Feature requests

Open an issue with a clear use case. Why do you need this? How would it work?

## Pull requests

1. Fork the repo
2. Create a branch: `git checkout -b fix/something`
3. Make your changes
4. Run tests: `make test`
5. Format: `gofmt -s -w .`
6. Push and open a PR

Keep PRs focused. One fix per PR.

## Protocol spec changes

IACP is a protocol spec, not just code. Spec changes go in `spec/iacp_v0.2_spec.md`. If you're proposing a new message type or rule change, open an issue first to discuss.

## Code style

- `gofmt -s -w .` before committing
- No line-by-line comments on obvious code
- Comment the "why", not the "what"
- Tests go in the same package as the code
