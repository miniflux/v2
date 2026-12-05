# Command Line Usage

```
miniflux [flags]
```

Without a command flag, Miniflux starts the daemon: the HTTP server, the feed scheduler, and the cleanup jobs.

- Flags can start with one or two dashes.
- Commands read the [configuration](configuration.md) from the environment and the configuration file, like the daemon.
- On failure, commands print the error and exit with code 1.

| Flag | Description |
| --- | --- |
| `-c`, `-config-file` *path* | Load a configuration file. Environment variables override its values. |
| `-config-dump` | Print the parsed configuration and exit. The output includes secrets like passwords. |
| `-create-admin` | Ask for a username and password, create an admin user, and exit. |
| `-debug` | Set the log level to debug, like `LOG_LEVEL=debug`. |
| `-export-user-feeds` *username* | Print the feeds of the user as OPML and exit. |
| `-flush-sessions` | Delete all sessions (log out all users) and exit. |
| `-h`, `-help` | Show the list of flags and exit. |
| `-healthcheck` *endpoint* | Check the endpoint and exit. See [Health Check](#health-check). |
| `-i`, `-info` | Show build information and exit. |
| `-migrate` | Run database migrations and exit. |
| `-refresh-feeds` | Refresh a batch of feeds and exit. |
| `-reset-feed-errors` | Clear the errors of all feeds and exit. |
| `-reset-feed-next-check-at` | Schedule all feeds to be checked now and exit. |
| `-reset-password` | Ask for a username and a new password, change the password, and exit. |
| `-run-cleanup-tasks` | Delete old sessions, archive old entries, and exit. |
| `-v`, `-version` | Show the version and exit. |

## Health Check

```bash
miniflux -healthcheck auto
miniflux -healthcheck https://miniflux.example.org/healthcheck
```

- `auto` builds the endpoint from the first `LISTEN_ADDR` address and the base path of `BASE_URL`, for example `http://127.0.0.1:8080/healthcheck`.
- The check fails if the endpoint doesn't answer within 3 seconds or doesn't return the status 200.
- The exit code is 0 on success and 1 on failure.

## Create an Admin User

```
$ miniflux -create-admin
Enter Username: admin
Enter Password:
```

To create the admin user without a terminal, set `CREATE_ADMIN=1`, `ADMIN_USERNAME`, and `ADMIN_PASSWORD` when starting the daemon.

## Export Feeds

```bash
miniflux -export-user-feeds alice > feeds.opml
```

## Run Database Migrations

```bash
DATABASE_URL="postgres://miniflux:secret@localhost/miniflux?sslmode=disable" miniflux -migrate
```

To run the migrations each time the daemon starts, set `RUN_MIGRATIONS=1`.
