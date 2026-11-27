Rustdesk Api Server Pro
============

[English](README.md) | [简体中文](README_CN.md)

This open-source API server implements RustDesk client APIs and provides a web interface for administration.

![Dashboard](./img/1.jpeg "Dashboard")

> We strive to achieve functionality with the simplest possible code and structure!

## Features

- Target RustDesk client version 1.5.3
- Go API server
- Visual management interface
  - Internationalization support
  - Statistics panel
  - User Management
  - 2FA & Email Verify Code
  - Session Management
  - Log Audit
- Lightweight & Cross Platform
  - Minimal sqlite
  - Support for major operating systems and architectures

## RustDesk 1.5.3 compatibility

Server releases use `<RustDesk client version>-v<revision>`. For example, `1.5.3-v1` is followed by `1.5.3-v2`. When adopting a new client version, update `RUSTDESK_VERSION` alongside the compatibility information here. The first release for that client starts at `-v1`. Returning to a previously adopted client continues its revision sequence.

- Local account login, account refresh, logout, and an empty JSON list for third-party sign-in options.
- Heartbeat and system information, including the numeric version format used by clients from 1.4.6 through 1.5.3.
- Flutter personal address books and the legacy Sciter address book endpoint. Sciter saves stay in the legacy book and preserve contacts in Flutter books.
- Connection, file transfer, and alarm audit ingestion. A retry with the same event nonce is deduplicated for at least five minutes. The audit-note API binds the note to the token of the signed-in client that requests the audit GUID with the session ID and matching peer ID.

Before starting the updated API server manually, run `rustdesk-api-server-pro sync` from the directory containing `server.yaml` to update the existing database schema. The Docker entrypoint runs this command at startup.

The relay manager records each daemon's process ID and creation identity in `rustdesk-server/daemons.json`. Before upgrading an installation that has `hbbr.pid` or `hbbs.pid`, verify and stop those processes through the operating system, then remove their old PID files. The next `rustdesk start` writes the new tracking record. Linux daemon management requires kernel support for PID file descriptors (Linux 5.3 or later).

In the RustDesk client, set **API Server** to the URL of this service. The `rustdesk install --version` command selects a release of [RustDesk Server OSS (`hbbs` and `hbbr`)](https://github.com/rustdesk/rustdesk-server/releases). Its version numbers are independent of the desktop client.

The API server supports local accounts, personal books and explicitly shared books. On a shared book, each recipient needs an `address_book_grant` row for their account and the book. The effective rule is the lower of the book and grant rules (1 read, 2 read/write, 3 full control). The owner retains full control. OIDC, managed device groups, custom-client deployment, recording uploads, and server-side switch grants are outside the supported API surface. Switch grants require integration with a rendezvous server that verifies device keys and consumes the grants.

Run `cd backend && go test ./...` to exercise the HTTP contract against SQLite. The tests use requests modeled on the [RustDesk 1.5.3 client](https://github.com/rustdesk/rustdesk/tree/1.5.3) and include legacy request formats.

## Woodpecker CI

The automatic PR checks and releases run on Woodpecker 3.20.1. Activate this repository on your Woodpecker server with a Linux Docker agent and the default configuration directory (`.woodpecker/`). Enable the `pull_request_metadata` event in the project settings to recheck edited PR titles and descriptions.

Configure the following Woodpecker repository secrets. Use repository-scoped fine-grained tokens for GitHub API access and a classic PAT for the container registry.

| Woodpecker secret | Allowed events | Required access |
| --- | --- | --- |
| `gh_pr_read` | `pull_request`, `pull_request_metadata` | Pull requests (read), Contents (read) |
| `gh_token` | `push`, `manual` | Contents (write), with permission to force-push the amended release commit to `master` |
| `ghcr_token` | `push`, `manual` | Classic PAT with `write:packages` and write access to the repository’s GHCR package |

PRs targeting `master` run the devflow checks, Go vet and tests, ESLint, TypeScript checks and the frontend build. Pushes to `master` run the project checks before release. Woodpecker builds six ZIP archives from the amended commit. It packages the two Linux distributions into a GHCR image for amd64 and arm64, tags it with the GitHub release tag and `latest`, then uploads the ZIPs and publishes the GitHub Release. To resume a draft after an interrupted build or upload, start a manual pipeline on the amended `master` commit and select `devflow-release`.

To validate the workflow definitions locally, run `woodpecker-cli lint --strict .woodpecker` with CLI 3.20.1. The manual Playwright and Docker workflows are available in GitHub Actions. Manual Docker builds use `manual-<commit SHA>` tags.

## Playwright E2E (Full-stack)

- Covered cases: `login`, `devices`, `users`, `audit`
- E2E test files are under `soybean-admin/tests/e2e`
- Filter tests use Python 3 to seed the test server’s SQLite database and remove their rows afterwards. Set `E2E_SQLITE_PATH` when the test database is outside `backend/server.db`.

### Prerequisites

1. Start backend API and create admin user:

```shell
cd backend
go run . sync
go run . user add admin admin123456 --admin
E2E_SKIP_CAPTCHA=true go run . start
```

2. Install frontend dependencies and Playwright browser:

```shell
cd soybean-admin
pnpm i
npx playwright install chromium
```

### Run tests

```shell
cd soybean-admin
E2E_ADMIN_USER=admin E2E_ADMIN_PASS=admin123456 pnpm test:e2e
```

### CI

- `build-release.yml` supports optional full-stack Playwright E2E.
- Trigger `workflow_dispatch` with `run_playwright_e2e=true`.

## Deploying with Docker(recommend)

1. Pull the image. For a private package, first sign in with a GitHub account that can read the package and a classic PAT with `read:packages`. Enter the token at the Docker password prompt.

```shell
docker login ghcr.io -u YOUR_GITHUB_USERNAME
docker pull ghcr.io/lollinoo/rustdesk-api-server-pro-internal:latest
```

2. create config
```shell
cat > /your/path/server.yaml <<'EOF'
signKey: "sercrethatmaycontainch@r$32chars" # this is the token signing key. change this before start server
debugMode: false # debug mode
db:
  driver: "sqlite"
  dsn: "./server.db"
  timeZone: "Asia/Shanghai" # setting the time zone fixes the database creation time problem
  showSql: false
  # driver: "mysql"
  # dsn: "root:123@tcp(localhost:3306)/test?charset=utf8mb4"
httpConfig:
  printRequestLog: false
  staticdir: ""
  port: ":12345" # api server port

smtpConfig:
  host: "127.0.0.1"
  port: 1025
  username: "test"
  password: "test"
  encryption: "none" # none ssl/tls starttls
  from: "test@localhost.com"

jobsConfig:
  deviceCheckJob:
    duration: 30
EOF

```

3. run image
```shell
docker run \
  --name rustdesk-api-server-pro \
  -d \
  -e ADMIN_USER=admin \
  -e ADMIN_PASS=yourpassword \
  -e TZ=Asia/Shanghai \
  -p 8080:12345 \
  -v /your/path:/app/data \
  ghcr.io/lollinoo/rustdesk-api-server-pro-internal:latest
```

4. add your admin account(This step can be ignored if an environment variable is set to initialize the administrator account password, but I still recommend that you create the administrator account this way instead of initializing it with an environment variable)
   
```shell
docker exec -w /app/data rustdesk-api-server-pro rustdesk-api-server-pro user add admin yourpassword --admin
```

> The sample configuration listens on port `12345`. The Docker command above publishes it on host port `8080`.

> Default configuration file path `/app/data/server.yaml`, you can specify your own configuration file with `-v`.

### Docker Compose

From the directory containing `docker-compose.yaml`, place your configuration in `./data/server.yaml` and run:

```shell
docker compose pull
docker compose up -d
```

Compose defaults to `latest`. To pin a release, set `RUSTDESK_IMAGE_TAG` in a `.env` file next to the Compose file (for example, `RUSTDESK_IMAGE_TAG=v1.5.3-v1`) and run the same commands. To create an administrator on first startup, set both `ADMIN_USER` and `ADMIN_PASS` in the deployment environment or create the account with `docker exec` as shown above.

### Environment variables

| Variables  | Default Values | Description                                                    |
|:----------:|:--------------:|:--------------------------------------------------------------:|
| ADMIN_USER | -              | Default administrator account                                  |
| ADMIN_PASS | -              | Default administrator password                                 |
| TZ         | -              | Container OS timezone; must match the app setting in YAML file |

## Build from source

### Required

- Golang >= 1.21.4
- NodeJs ~= latest(recommend LTS)version
- pnpm 9

### Build

1. Get source code

```shell
git clone https://github.com/lollinoo/rustdesk-api-server-pro-internal.git
```

2. Build the api-server

```shell
cd backend && go build
```

3. Build the frontend
   
```shell
cd soybean-admin && pnpm i && pnpm build
```

### Run

#### api-server

Assuming the compiled binary file is called `rustdesk-api-server-pro.exe`.

1. Synchronize the database table structure
   
```shell
rustdesk-api-server-pro.exe sync
```

2. Add your first user
   
```shell
rustdesk-api-server-pro.exe user add admin yourpassword --admin
```

> --admin is optional, when enabled the added user is an administrator user, otherwise it is a regular user

3. Start the server
   
```shell
rustdesk-api-server-pro.exe start
```

> Listening on port `8080` by default

#### Web Management Interface

For this step you need a web server software (e.g. nginx, apache, etc.), by copying the packaged product to the web root directory.

Typically, the packaged product is in the `soybean-admin/dist` directory.

Reverse Proxy Configuration, you need to configure reverse proxy in `nginx` or other WEB servers, through the reverse proxy server can access the interface address correctly.

Here's my backend reverse proxy configuration for you to refer to:

```nginx
#PROXY-START /api for rustdesk client
location ^~ /api
{
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host 127.0.0.1;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header REMOTE-HOST $remote_addr;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_http_version 1.1;
    # proxy_hide_header Upgrade;

    add_header X-Cache $upstream_cache_status;
}
#PROXY-END/

#PROXY-START /admin for web-ui
location ^~ /admin
{
    proxy_pass http://127.0.0.1:8080/admin;
    proxy_set_header Host 127.0.0.1;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header REMOTE-HOST $remote_addr;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_http_version 1.1;
    # proxy_hide_header Upgrade;

    add_header X-Cache $upstream_cache_status;
}
#PROXY-END/
```

## CLI help

```shell
Usage:
  rustdesk-api-server-pro [command]

Available Commands:
  completion  Generate the autocompletion script for the specified shell
  help        Help about any command
  rustdesk    About rustdesk-server command
  start       Start the api-server
  sync        The api-server database synchronization
  user        User management

Flags:
  -h, --help   help for rustdesk-api-server-pro

Use "rustdesk-api-server-pro [command] --help" for more information about a command.
```

## Origin and licensing

This independently maintained version derives from [lantongxue/rustdesk-api-server-pro](https://github.com/lantongxue/rustdesk-api-server-pro) and includes changes for RustDesk 1.5.3 compatibility and internal deployment. The root [LICENSE](LICENSE) contains the GNU AGPLv3. The original project carries a 2024 copyright notice for lantongxue. Earlier upstream documentation described the project as MIT. Soybean Admin components retain their [MIT license and copyright notice](soybean-admin/LICENSE).

When deploying a modified version, make its Corresponding Source available to users who interact with it over a network. Set `VITE_SOURCE_URL` to a location those users can access for the exact deployed revision. Pass it to Docker as `--build-arg VITE_SOURCE_URL=<url>`.

### Authenticating device reports

The heartbeat, system information, connection audit, file audit and alarm endpoints require an enrolled signing device or an authenticated device gateway that signs on its behalf. Stock clients sending unsigned reports receive HTTP 401. Account login alone does not enroll a device. The admin console and account login keep their existing authentication mechanisms.

Generate a separate Ed25519 key pair for each device. Store the private key on the reporting device or its trusted gateway. Configure the server with the device ID, UUID and standard Base64 encoding of the **raw 32-byte public key**, then restart it. Missing registrations disable reporting for the device. Replace the public key to rotate the credential or remove the registration to revoke it.

```yaml
deviceReports:
  "100200300":
    uuid: "your-device-uuid"
    publicKey: "<base64-encoded raw Ed25519 public key>"
```

Send reports over HTTPS. Set `X-Report-Time` to the current Unix time in seconds. Join the following five strings with a single LF between strings and no trailing newline. Sign these UTF-8 bytes using Ed25519 and put the standard Base64 signature in `X-Report-Signature`.

1. The literal `rustdesk-report-v1`
2. The uppercase HTTP method
3. The escaped HTTP path seen by the API server, excluding the query string
4. The exact value of `X-Report-Time`
5. The lowercase hexadecimal SHA-256 digest of the JSON body bytes

Include the registered `id` and `uuid` in the body. The server allows two minutes of clock skew and at most 1 MiB per report. Every audit event also requires a UUID `nonce`; reuse the same nonce when retrying an event. The server retains successful audit nonces for five minutes. Use the session-token-bound `PUT /api/audit` flow to edit a note. The older note mutation through connection reports is retired.
