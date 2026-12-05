# Contributing to Miniflux

Miniflux is a minimalist and opinionated feed reader. Its feature set is kept small on purpose, and improving existing features comes before adding new ones. Read [Opinionated?](https://miniflux.app/opinionated.html) and the [FAQ](https://miniflux.app/faq.html) before proposing a change.

## Questions, Bugs, and Feature Requests

- Ask questions in [GitHub Discussions](https://github.com/miniflux/v2/discussions).
- Report bugs and request features with the [issue templates](https://github.com/miniflux/v2/issues/new/choose). Search existing issues first.
- Report security vulnerabilities privately, as described in [SECURITY.md](SECURITY.md).

Miniflux is maintained by volunteers. If you need a feature, the surest way to get it is to discuss it in an issue and then send a pull request.

## Development Environment

You need Git, Go (the version in [`go.mod`](go.mod)), and PostgreSQL. Docker is only required to build container images and packages.

The [dev container](.devcontainer) comes with Go and PostgreSQL already set up, and it works with GitHub Codespaces.

To work locally, fork the repository, clone it, and start PostgreSQL if you don't already have a server:

```bash
git clone https://github.com/YOUR_USERNAME/v2.git miniflux
cd miniflux
docker run -d --rm --name miniflux-db -p 5432:5432 \
  -e POSTGRES_DB=miniflux2 \
  -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres \
  postgres
```

The data is deleted when the container stops. Add `-v miniflux-db:/var/lib/postgresql` to keep it.

Build and start Miniflux in debug mode:

```bash
make run
```

This runs the database migrations and creates the user `admin` with the password `test123`. Open <http://127.0.0.1:8080>. To use another database, set `DATABASE_URL`.

## Tests and Linters

| Command | Description |
| --- | --- |
| `make test` | Runs the unit tests with the race detector and coverage. |
| `make lint` | Runs `go vet`, `gofmt`, and [golangci-lint](https://golangci-lint.run/), which must be installed. |
| `make integration-test` | Tests the storage layer and the REST, Fever, and Google Reader APIs against PostgreSQL. |
| `make clean-integration-test` | Drops the integration test database. |

Integration tests need `psql` and a local PostgreSQL user `postgres` with the password `postgres`. They create a `miniflux_test` database and start the server in-process.

In addition, the CI runs the unit tests on macOS and Windows, runs the integration tests on the oldest and newest supported PostgreSQL versions, lints `internal/ui/static/js` with JSHint and ESLint, and checks commit messages.

## Building

| Command | Description |
| --- | --- |
| `make miniflux` | Builds the binary for the current platform. Set `VERSION` to embed a version number. |
| `make build` | Builds binaries for all supported platforms. Use a single target such as `make linux-arm64` or `make darwin-arm64` for one platform. |
| `make docker-image` | Builds an Alpine image tagged `miniflux/miniflux:dev`, or tagged with the version on a release tag. Set `DOCKER_IMAGE` to rename it. |
| `make docker-image-distroless` | Builds the same image on distroless, with a `-distroless` tag suffix. |
| `make docker-images VERSION=x.y.z` | Builds multi-platform images with buildx and pushes them to `DOCKER_IMAGE`. |
| `make rpm`, `make debian` | Builds an RPM or Debian package in a container. `make debian-packages` builds Debian packages for all architectures. |
| `make clean` | Removes the binaries and packages. |

Prometheus support can be left out of the binary with `GOFLAGS=-tags=noprometheus make miniflux`. These builds have no metrics endpoint, and they reject `METRICS_COLLECTOR=1`. When you change the metrics code, run both `go test ./...` and `go test -tags noprometheus ./...`.

## Translations

Translations are in [`internal/locale/translations`](internal/locale/translations). The [translation guide](internal/locale/README.md) explains how to update a language or add a new one.

## Pull Requests

A pull request is easier to review, and more likely to be merged, when it:

- Makes one focused change and doesn't depend on another open pull request.
- Adds tests for new behavior and bug fixes.
- Passes `make lint` and `make test`, and also `make integration-test` when it changes the storage layer or an API.
- Follows the existing code style and patterns. New Go files start with the SPDX license header.
- Updates the documentation it affects: the API references in `internal/api`, `internal/fever`, and `internal/googlereader`, the translation guide, and the man page `miniflux.1` for configuration options.
- Uses [Conventional Commits](https://www.conventionalcommits.org/), for example `fix(api): return 404 for unknown feeds`. The allowed types are `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `security`, `style`, and `test`.
- Explains what changed and why, how it was tested, and which issue it fixes.

Pull requests that add dependencies without a strong reason, break existing behavior, degrade performance, make radical UI changes, or don't fit the project's philosophy are unlikely to be accepted.

### AI-Generated Pull Requests

You may use AI tools, but you are responsible for what you submit:

- Read, understand, and test every line. Be ready to explain it during the review.
- Keep the diff small and easy to review. Remove what these tools tend to add: extra abstractions, comments that repeat the code, tests that check nothing useful, and changes unrelated to the pull request.
- Write the description yourself, in a few sentences, instead of pasting a generated summary.

Large or hard-to-review pull requests that the author doesn't seem to understand may be closed without a detailed review.
