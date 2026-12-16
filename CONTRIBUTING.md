# Contributing to Miniflux

Miniflux is a minimalist and opinionated feed reader. The number of features is intentionally limited, and improving existing features is more important than adding new ones. Read [Opinionated?](https://miniflux.app/opinionated.html) before proposing a change.

## Questions, Bugs, and Feature Requests

- Use [GitHub Discussions](https://github.com/miniflux/v2/discussions) for questions.
- Use the [issue templates](https://github.com/miniflux/v2/issues/new/choose) for bug reports and feature requests. Search existing issues first.
- See [SECURITY.md](SECURITY.md) to report a security vulnerability.

This is a volunteer project. If you need a feature, consider contributing it.

## Development Environment

Requirements:

- Git
- Go (see [`go.mod`](go.mod) for the version)
- PostgreSQL
- Docker, only to build container images and packages

A [dev container](.devcontainer) is available for VS Code and GitHub Codespaces.

Fork the repository and clone it:

```bash
git clone https://github.com/YOUR_USERNAME/v2.git miniflux
cd miniflux
```

If you don't have a PostgreSQL server, start one with Docker:

```bash
docker run -d --rm --name miniflux-db -p 5432:5432 \
  -e POSTGRES_DB=miniflux2 \
  -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres \
  postgres
```

Data is lost when the container stops. Add `-v miniflux-db:/var/lib/postgresql` to keep it.

Run Miniflux in debug mode:

```bash
make run
```

Open <http://127.0.0.1:8080> and log in with `admin` / `test123`. Set `DATABASE_URL` to use another database.

## Tests and Linters

| Command | Description |
| --- | --- |
| `make test` | Unit tests, with the race detector and coverage |
| `make lint` | `go vet`, `gofmt`, and [golangci-lint](https://golangci-lint.run/) (must be installed) |
| `make integration-test` | Integration tests for the storage layer and the REST, Fever, and Google Reader APIs |
| `make clean-integration-test` | Drop the integration test database |

Integration tests require `psql` and a PostgreSQL user `postgres` with the password `postgres`. They use a `miniflux_test` database. You don't need to run Miniflux, the tests start their own server.

The CI also runs the unit tests on macOS and Windows, lints the JavaScript code with JSHint and ESLint, and checks commit messages.

## Building

| Command | Description |
| --- | --- |
| `make miniflux` | Binary for the current platform (set `VERSION` to embed a version number) |
| `make build` | Binaries for all platforms, or one platform with `make linux-arm64`, `make darwin-arm64`, etc. |
| `make docker-image` | Alpine image, tagged `miniflux/miniflux:dev` (set `DOCKER_IMAGE` to change the name) |
| `make docker-image-distroless` | Distroless image, tagged `miniflux/miniflux:dev-distroless` |
| `make docker-images VERSION=x.y.z` | Multi-platform images, built with buildx and pushed to `DOCKER_IMAGE` |
| `make rpm` | RPM package, built in Docker |
| `make debian` | Debian package for amd64, built in Docker |
| `make debian-packages` | Debian packages for all architectures |
| `make clean` | Remove binaries and packages |

To build without Prometheus support, use the `noprometheus` build tag: `GOFLAGS=-tags=noprometheus make miniflux`. If you change the metrics code, test both variants with `go test ./...` and `go test -tags noprometheus ./...`.

## Translations

Translation files are in [`internal/locale/translations`](internal/locale/translations). See the [translation guide](internal/locale/README.md) to update or add a language.

## Pull Requests

- One change per pull request. Don't create pull requests that depend on other pull requests.
- Add tests for new features and bug fixes.
- Run `make lint` and `make test`. Run `make integration-test` if you changed the storage layer or an API.
- Follow the existing code style. New Go files must start with the SPDX license header.
- Update the documentation: the user docs in [`docs`](docs), the API references in `internal/api`, `internal/fever`, and `internal/googlereader`, the translation guide, and the man page `miniflux.1`. A new configuration option or command line flag goes in both `miniflux.1` and `docs/configuration.md` or `docs/cli.md`.
- Use [Conventional Commits](https://www.conventionalcommits.org/) for commit messages, for example `fix(api): return 404 for unknown feeds`. Allowed types: `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `security`, `style`, `test`.
- Describe what changed and why, how you tested it, and link the related issue.

Things to avoid:

- Breaking changes, regressions, and security issues.
- Unnecessary dependencies.
- Slowing down the software.
- Radical changes to the user interface.
- Changes that don't fit the project's philosophy.

## AI Tools

You can use AI tools, but you are responsible for everything you submit: code, tests, documentation, commit messages, issues, and comments. How it was written doesn't matter.

- Review and test every line before asking for a review. You must be able to explain every change.
- Follow the existing code and documentation style.
- Keep the pull request small and easy to review.
- Remove unnecessary abstractions, comments that repeat the code, useless tests, and unrelated changes.
- Write the pull request description yourself. Start with a short summary of what changed and why. If writing it is too much work, the change is probably not worth submitting.
- For a bug report or a bug fix, explain who is affected and how. Say if the problem happens in practice or is only theoretical. Not every bug is worth fixing.
- Don't list AI tools as co-authors in commit messages. Only people can be responsible for a change.
- Don't post unreviewed AI output in issues, discussions, or review comments.
- To get early feedback on unfinished work, open a draft pull request and say so.

Pull requests and issues that don't follow these rules, are too large, or that the author can't explain will be closed without review.
