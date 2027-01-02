# Use actr from another computer

[Back to the wiki start](README.md) · [What actr is](what-and-why.md)

## What it is

actr can run on a computer that you do not sit at, for example a small server at home or a rented one. The runner takes jobs there. You open the web dashboard from another machine, and log in with an **access key**.

The runner and the dashboard are separate: two services and two config files (`config.yaml` and `web.yaml`). Each part installs itself.

## Set up a new server

Run these on the server:

1. Register the runner: `actr register` (see the [README](../../README.md#1-register)).
2. Install and start the runner service:

   ```sh
   actr runner install
   actr runner start
   ```

3. Install and start the dashboard, for your home network:

   ```sh
   actr web install --host 0.0.0.0
   actr web start
   ```

   Or with an HTTPS address:

   ```sh
   actr web install --public-url https://actr.example.com
   actr web start
   ```

See [three ways to reach the server](#three-ways-to-reach-the-server).

## `actr web install`

The command saves the settings in `web.yaml` and installs the dashboard as a service. It does not start it: `actr web start` does. It never touches the runner or its jobs.

```sh
actr web install                                        # only for this computer
actr web install --host 0.0.0.0                         # for your home network
actr web install --public-url https://actr.example.com  # with an HTTPS address
```

If others can reach the dashboard (the last two), you log in with an access key. The first time, the command makes the key `main`, with the role `admin`, and prints it. It makes no key if there is an `auth_token` or a key that still works.

```text
Web service installed successfully
Access key "main" (shown one time, save it now):
  actr_key_...
Start it:   actr web start
Browser:    open http://192.168.1.20:18490 and enter the access key
More keys:  actr keys create <name>
```

**Save the key now.** actr stores only a fingerprint (a hash) of it, so it cannot show it again.

You can run the command again, for example to change an option. It keeps your keys. If the dashboard runs, restart it to use the new settings: `actr web stop && actr web start`.

The dashboard works without a running runner, but then shows that the daemon is stopped. It reads the runner's data from the config folder. If you give `--config-dir`, give the same folder to `actr runner` and `actr web`.

### Options

| Option | What it does |
|---|---|
| `--host <address>` | The address to listen on, such as `192.168.1.20`. `0.0.0.0` means all addresses of the computer. |
| `--public-url <url>` | The HTTPS address that people use, such as `https://actr.example.com`. No path. `--public-url ""` removes the address. |
| `--port <number>` | The port. Default `18490`. |
| `--name <name>` | A name for this server: 1 to 40 characters from `a-z`, `0-9` and `-`. No `-` first or last. Default: taken from the computer's name. |
| `--secure-cookie` | The browser sends the login cookie only over HTTPS. Set by itself with `--public-url`. |
| `--bin <path>` | The actr program that the service runs. Default: the one you run now. |
| `--config-dir <folder>` | The config folder. Default `~/.actr`. |

`--host` and `--public-url` say how the dashboard is reached. If you give only one, the other goes back to its default: `--public-url` alone listens only on the computer itself, and `--host` alone removes a saved `public_url`. If you give neither, both stay.

## Three ways to reach the server

**1. A home network that you trust.**

```sh
actr web install --host 0.0.0.0
```

The connection is **not encrypted**: without HTTPS, others in the network can read your access key. The command says so. To hide this warning in the terminal and in the page, set `allow_http: true` in `web.yaml`. Give the computer a fixed address in your router, so that it does not change. Then open, for example, `http://192.168.1.20:18490`.

**2. An HTTPS address.** `--public-url` does not create the address or the certificate. You run a reverse proxy: a program such as Caddy or nginx that holds the certificate for `actr.example.com` and passes requests on to `http://127.0.0.1:18490`.

```sh
actr web install --public-url https://actr.example.com
```

With Caddy, add this to its `Caddyfile` and reload Caddy. It gets the certificate by itself when the name points to this computer and ports 80 and 443 can be reached from the internet:

```caddy
actr.example.com {
	reverse_proxy 127.0.0.1:18490
}
```

If the proxy runs on another computer, give both options, and put the address of the actr computer into the proxy's settings, such as `reverse_proxy 192.168.1.20:18490`. The way between the two computers is not encrypted.

```sh
actr web install --host 192.168.1.20 --public-url https://actr.example.com
```

**3. A private network,** such as a VPN between your machines. Use the address that this computer has in that network:

```sh
actr web install --host 192.168.1.20
```

## Keys and roles

Every key has a name and a role.

| Role | What it may do |
|---|---|
| `admin` | Everything. |
| `observer` | Only look: runners, runs, logs and graphs. |

An observer key may **not** change anything: it cannot start or stop the runner, set or delete secrets, clean up storage, change storage limits, or install updates. It also cannot see the list of secrets.

A login in the browser lasts up to 30 days. To end it: **Settings → General → Log out**.

No key is needed when the dashboard can be reached only from the computer it runs on: no `public_url`, no network `host`, and no `auth_token`.

### `actr keys`

Run these on the computer with the server. They need no login, and the server does not have to run. Add `--config-dir <folder>` if the server does not use `~/.actr`.

| Command | What it does |
|---|---|
| `actr keys create <name>` | A new key. Role `observer`, never expires. |
| `actr keys create <name> --role admin` | A new key with the role `admin`. |
| `actr keys create <name> --expires 90d` | A key that stops after 90 days (1 to 3650, days only). |
| `actr keys list` | Name, role, created, expires and last use. `--json` for programs. |
| `actr keys rotate <name>` | A new key under the same name. Asks first. |
| `actr keys revoke <name>` | Removes the key. Asks first. |

Without a terminal, `rotate` and `revoke` need `--yes`.

### Changing a key

```sh
actr keys rotate main
```

The old key stops at once, and so do the logins made with it. A page that gets live data can go on for up to 5 seconds. The name, the role and the lifetime stay: a 90-day key gets 90 new days.

### A script or program

Send the key in a header. Do not put it in an address.

```sh
curl -H "Authorization: Bearer $ACTR_KEY" https://actr.example.com/api/status
```

`ACTR_KEY` is only a name for your own shell variable.

## A lost key

On the server computer:

```sh
actr keys list
actr keys rotate <name>
```

`list` shows the names. Or make a new key with `actr keys create <name> --role admin`.

## The old token setting

If you set `auth_token` or `ACTR_WEB_TOKEN` before, it still works as an `admin` key. `actr keys list` shows it as `(setting)`. `rotate` and `revoke` do not work on it: change or remove it where you set it. A browser that was open before the update asks for it once.

A dashboard that runs as a service does not get `ACTR_WEB_TOKEN` from your shell. actr no longer makes up a token by itself. If you used such a token, make a key: `actr keys create main --role admin`.

## `web.yaml`

The web settings are in `web.yaml` in the config folder (`~/.actr`).

```yaml
name: home-server
public_url: https://actr.example.com
host: 127.0.0.1
port: 18490
```

| Field | Meaning |
|---|---|
| `host` | Address to listen on. Default `127.0.0.1`: only this computer. |
| `port` | Default `18490`. |
| `public_url` | The HTTPS address that people use: `https://host` or `https://host:port`. |
| `allow_http` | `true`: "I trust this network". Hides the warning about plain HTTP in the terminal and in the page. |
| `name` | Name of this server. |
| `secure_cookie` | `true` makes the browser send the login cookie only over HTTPS. Set by itself with `public_url`. |
| `no_open` | `true`: `actr web` does not open a browser at start. |
| `auth_token` | The old token setting, see above. |

- While `web.yaml` exists, only it counts. Until then, actr reads `global.web` in `config.yaml`. The two are not mixed.
- `actr web install` writes `web.yaml`, and takes your `global.web` values with it. It does not change `config.yaml`. Comments that you wrote into `web.yaml` are lost when it writes the file again.
- The keys are not in this file. Their fingerprints and the logins are in `auth.json`, next to it.

## Linux: keep it running after logout

On Linux, your services stop when you log out, unless "linger" is on. If it is off, `actr web install` says so. Turn it on:

```sh
sudo loginctl enable-linger <user>
```

On macOS, the services run only while you are logged in. They stop when you log out.

## Android (Termux)

The same commands work. Register before `actr runner install`. A start after a reboot needs the Termux:Boot app. See [android.md](android.md).

## Problems

| You see | What to do |
|---|---|
| The address does not open | Run `actr web status`. Then read `~/.actr/web.log`, or on Termux the log in `$PREFIX/var/log/sv/actr-web/`. |
| `This key does not work here.` | The key was rotated, revoked or has expired, or belongs to another server. See [a lost key](#a-lost-key). |
| An error that names `auth.json` | Read the error first. Check the file permissions and the free disk space. If the file is damaged, no key in it works: make a copy of it, then restore it, or delete it and run `actr keys create main --role admin`. |

A job step that prints an access key shows `***` in its log.

To remove the services: `actr web uninstall` and `actr runner uninstall`.
