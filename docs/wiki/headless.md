# Headless mode

[Back to the wiki start](README.md) · [What actr is](what-and-why.md)

## What it is

Headless means: actr runs on a computer that you do not sit at, for example a small server at home or a rented one. The runner takes jobs there. You open the web dashboard from another machine, and log in with an **access key**.

## The one command

First register the runner on that computer (`actr register`, see the [README](../../README.md#1-register)). Then run this there:

```sh
actr service install --headless --public-url https://actr.example.com
```

This needs an HTTPS address that leads to the computer. If you have none, see [three ways to reach the server](#three-ways-to-reach-the-server).

The command:

1. saves the settings in `web.yaml`,
2. installs and starts the runner service,
3. makes the access key `main`, with the role `admin`, when there is no `auth_token` and no key that still works (an expired `main` is replaced),
4. installs and starts the web dashboard service,
5. prints the address, and the new key if it made one.

```text
Runner service installed and started.
Server running at https://actr.example.com
Access key "main" (shown one time, save it now):
  actr_key_...
Browser:    open the address and enter the access key
More keys:  actr keys create <name>
```

**Save the key now.** actr stores only a fingerprint (a hash) of it, so it cannot show it again.

You can run the command again, for example to change an option. It keeps your other settings and your keys. It makes a new `main` key only in the case of step 3. It does not restart a runner that is running, so jobs go on. The dashboard is restarted.

If the runner is not registered yet, the command says `Register the runner: actr register`. On Termux, the runner service is then not installed: register, and run the command again.

### Options

| Option | What it does |
|---|---|
| `--public-url <url>` | The HTTPS address that people use, such as `https://actr.example.com`. No path. Without `--host`, the dashboard then listens only on the computer itself. `--public-url ""` removes the address. |
| `--host <address>` | The address to listen on, such as `192.168.1.20`. |
| `--port <number>` | The port. Default `18490`. |
| `--allow-http` | Serve plain HTTP on the network. |
| `--name <name>` | A name for this server: 1 to 40 characters from `a-z`, `0-9` and `-`. No `-` first or last. Default: taken from the computer's name. |

All options in this table need `--headless`.

## Three ways to reach the server

**1. An HTTPS address (best).** You run a reverse proxy: a program such as Caddy or nginx that holds the certificate for `actr.example.com` and passes requests on to `http://127.0.0.1:18490`.

```sh
actr service install --headless --public-url https://actr.example.com
```

If the proxy runs on another computer, add `--host 192.168.1.20`. Always give `--public-url` when you use a proxy.

**2. A private network,** such as a VPN between your machines. Use the address that this computer has in that network:

```sh
actr service install --headless --host 192.168.1.20 --allow-http
```

**3. A home network that you trust.** The command is the same as in way 2. The connection is **not encrypted**: without HTTPS, others in the network can read your access key. Give the computer a fixed address in your router, so that it does not change. Then open `http://192.168.1.20:18490`.

If you switch from way 1 to way 2 or 3, the last command removes the saved `public_url` and sets `secure_cookie` to `false`.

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

## Several servers

One dashboard can manage several computers that run actr. You add the others to it, and switch between them at the top of the page. This computer is called `host` in the list.

**Example with two computers.** On the one you do not sit at (register the runner first):

```sh
actr service install --headless --host 192.168.1.20 --allow-http --name home-server
```

It prints the key `main`, with the role `admin`. As in [way 3](#three-ways-to-reach-the-server), this connection is not encrypted. On your own computer:

```sh
actr web
```

In the page, open **Settings → Servers → Add server**, and enter the address `http://192.168.1.20:18490` and the key. The page then shows `home-server`. A key with the role `observer` works too, if you only want to look.

- **Log in.** `actr web` logs in the browser that it opens, so you need no key for this computer. Adding servers and managing keys always need a login: if the page says `Run actr web to log in`, run that command. A dashboard that others can reach (a network `host` or a `public_url`) asks for an access key instead.
- **Switch.** Choose `host` or a saved server. The choice is part of the page address (`?server=home-server`), so you can bookmark it.
- **Saved keys.** The servers and their keys are stored on this computer, in `servers.yaml` in the config folder (`~/.actr`), readable only by you.
- **Access keys.** **Settings → Access keys** lists the keys of the chosen server. There you make a key (role `observer` or `admin`, with or without an expiry), rotate one and revoke one. A new key is shown one time. You cannot revoke the key you are using.
- **Observer.** With an `observer` key you see the controls, but they are disabled and say `Needs an admin key`. The role of the saved key counts for that server. To manage the server list, you need the role `admin` on this computer.
- **Job containers** cannot mount the actr config folder, a folder that contains it, or anything inside it. The job's own workspace and temporary folder are not affected. Such a job fails with `reaches the actr config folder and is not allowed`.

## The old token setting

If you set `auth_token` or `ACTR_WEB_TOKEN` before, it still works as an `admin` key. `actr keys list` shows it as `(setting)`. `rotate` and `revoke` do not work on it: change or remove it where you set it. A browser that was open before the update asks for it once.

A dashboard installed with `--headless` does not get `ACTR_WEB_TOKEN` from your shell. actr no longer makes up a token by itself. If you used such a token, make a key: `actr keys create main --role admin`.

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
| `allow_http` | `true` if you accept plain HTTP on the network. |
| `name` | Name of this server. |
| `secure_cookie` | `true` makes the browser send the login cookie only over HTTPS. Set by itself with `public_url`. |
| `no_open` | `true`: do not open a browser at start. A service keeps the value from its installation: after a change, run `actr web install` again. A `--headless` service never opens a browser. |
| `auth_token` | The old token setting, see above. |

- While `web.yaml` exists, only it counts. Until then, actr reads `global.web` in `config.yaml`. The two are not mixed.
- `actr service install --headless` and `actr web install` write `web.yaml`, and take your `global.web` values with them. They do not change `config.yaml`. Comments that you wrote into `web.yaml` are lost when they write it again.
- The keys are not in this file. Their fingerprints and the logins are in `auth.json`, next to it.

## Linux: keep it running after logout

On Linux, your services stop when you log out, unless "linger" is on. The command checks this and stops if it is off. Turn it on, then run the command again:

```sh
sudo loginctl enable-linger <user>
```

If the command cannot check linger, for example without `loginctl`, it warns and goes on.

On macOS, the services run only while you are logged in. They stop when you log out.

## Android (Termux)

The same command works. A start after a reboot needs the Termux:Boot app. See [android.md](android.md).

## Problems

| You see | What to do |
|---|---|
| `Other machines need a safe way to reach this server.` | Add `--public-url`, or `--host` with `--allow-http`. |
| `A dashboard is already running (PID N).` | Run `actr web stop`, then the command again. |
| `the server did not answer within 4 seconds` | Read `~/.actr/web.log`. On Termux, read the log in `$PREFIX/var/log/sv/actr-web/`. A new key is printed anyway: save it. |
| `This key does not work here.` | The key was rotated, revoked or has expired, or belongs to another server. See [a lost key](#a-lost-key). |
| An error that names `auth.json` | Read the error first. Check the file permissions and the free disk space. If the file is damaged, no key in it works: make a copy of it, then restore it, or delete it and run `actr keys create main --role admin`. |

A job step that prints an access key shows `***` in its log.

To remove the services: `actr web uninstall` and `actr service uninstall`.
