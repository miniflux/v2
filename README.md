Miniflux 2
==========

Miniflux is a minimalist and [opinionated](https://miniflux.app/opinionated.html) feed reader.
It's simple, fast, lightweight, and easy to install.

Website: <https://miniflux.app>

<a href="https://miniflux.app/screenshots.html">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://miniflux.app/images/overview-dark.png">
    <img src="https://miniflux.app/images/overview.png" alt="Miniflux">
  </picture>
</a>

Features
--------

- Supports RSS, Atom, and JSON Feed. Imports and exports OPML.
- Removes pixel trackers and tracking parameters. Blocks external JavaScript.
- Fetches the full content of articles, with custom scraper and rewrite rules.
- Filters articles with regex rules.
- Keyboard shortcuts, touch gestures, and a responsive interface. No mobile app needed.
- 25+ integrations with third-party services, webhooks, and a REST API.
- Works with mobile apps that support the Fever or Google Reader API.
- Authentication with passwords, passkeys, OAuth2, OpenID Connect, or a reverse proxy.
- Single Go binary. Only PostgreSQL is required.
- Available in 24 languages.

See the [full list of features](https://miniflux.app/features.html).

Try It
------

```bash
curl -O https://raw.githubusercontent.com/miniflux/v2/main/contrib/docker-compose/basic.yml
docker compose -f basic.yml up -d
```

Open <http://localhost> and log in with `admin` / `test123`.

For a real installation, read the [installation instructions](https://miniflux.app/docs/installation.html). Miniflux is available as a Docker image, Debian and RPM packages, and precompiled binaries.

Documentation
-------------

- [Installation](https://miniflux.app/docs/installation.html)
- [Configuration](docs/configuration.md)
- [Command line usage](docs/cli.md)
- [Filter, rewrite, and scraper rules](docs/rules.md)
- [Webhooks](docs/webhooks.md)
- [Upgrade](https://miniflux.app/docs/upgrade.html)
- [API](https://miniflux.app/docs/api.html)
- [FAQ](https://miniflux.app/faq.html)
- [All documentation](https://miniflux.app/docs/)

Contributing
------------

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.
Translations are documented in [internal/locale/README.md](internal/locale/README.md).
To report a security vulnerability, see [SECURITY.md](SECURITY.md).

License
-------

- Authors: Frédéric Guillot and [contributors](https://github.com/miniflux/v2/graphs/contributors)
- Distributed under the Apache 2.0 License
