# Installing GoEasyERP

## Technical name

The database, its user and the `OPENERP_*` settings keep the technical name `openerp`.

## Install with the script

Only Docker is needed: [Docker Desktop](https://www.docker.com/products/docker-desktop/) on
Windows or macOS, Docker Engine or Docker Desktop on Linux. Install and upgrade are the same one
line:

**Windows** (PowerShell, after Docker Desktop shows "Engine running"):

```powershell
irm https://raw.githubusercontent.com/hansjlachmann/goeasyerp/main/scripts/goeasyerp.ps1 | iex
```

**Linux, macOS, WSL**:

```bash
curl -fsSL https://raw.githubusercontent.com/hansjlachmann/goeasyerp/main/scripts/goeasyerp.sh | sh
```

After 2-3 minutes open http://localhost:8000 and create the first user with the setup token the
script shows (it is in `.env` too).

The script works in a folder of its own — `C:\GoEasyERP` on Windows, `~/goeasyerp` elsewhere
(another one: `$env:GOEASYERP_DIR = 'D:\GoEasyERP'` before the line in PowerShell,
`… | GOEASYERP_DIR=/srv/goeasyerp sh` in a shell). It checks that Docker runs Linux containers, keeps
the settings in `.env` (a new installation gets a random `JWT_SECRET` and database password; an
installation made by hand with an older `docker-compose.yml` keeps its secret, port and address,
and its database gets a password of its own instead of `openerp`), backs the database up into
`backups/` when GoEasyERP already runs, downloads the latest `docker-compose.yml` (the old one stays
as `docker-compose.yml.bak`), and starts GoEasyERP. Run the line again to upgrade.

To read the script before it runs, download it and run the file:

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/hansjlachmann/goeasyerp/main/scripts/goeasyerp.ps1 -OutFile goeasyerp.ps1
notepad goeasyerp.ps1
powershell -ExecutionPolicy Bypass -File goeasyerp.ps1
```

```bash
curl -fsSLO https://raw.githubusercontent.com/hansjlachmann/goeasyerp/main/scripts/goeasyerp.sh
less goeasyerp.sh
sh goeasyerp.sh
```

Without the script: save
[`docker-compose.local.yml`](https://raw.githubusercontent.com/hansjlachmann/goeasyerp/main/docker-compose.local.yml)
as `docker-compose.yml` in a folder of its own, create a file `.env` next to it with the lines
`JWT_SECRET=<any long random text>` and `POSTGRES_PASSWORD=<another long random text>`, and run
`docker compose up -d` in that folder. Upgrade: save the new file over it, then `docker compose
pull` and `docker compose up -d` (an installation from before `POSTGRES_PASSWORD` was required:
run the script once, which changes the password in the database and keeps it in `.env`).

Stop with `docker compose stop`, start again with `docker compose start` (in the folder). Never run
`docker compose down -v`: it deletes the database. Keep `JWT_SECRET` in `.env`: it also encrypts
stored passwords (SMTP Setup). A backup is restored with `docker compose exec -T db pg_restore -U
openerp -d openerp --clean --if-exists < backups/<file>.dump` (Linux shell; on Windows copy the file in
with `docker compose cp` first). For a server installation (HTTPS, backups) see
[docs/operations.md](operations.md).

## Windows 10/11 with Docker Desktop

Requirements: Windows 10 22H2 or Windows 11 (64-bit), virtualization enabled in the BIOS/UEFI
(Task Manager → Performance → CPU → "Virtualization: Enabled"), about 4 GB free memory and 10 GB
disk. Install [Docker Desktop](https://www.docker.com/products/docker-desktop/) with "Use WSL 2"
checked, restart when asked and start Docker Desktop until it shows "Engine running", then run the
PowerShell line above.

Docker must run Linux containers (the script checks it): if `docker info --format "{{.OSType}}"`
prints `windows`, right-click the Docker icon in the taskbar and choose "Switch to Linux
containers". GoEasyERP starts whenever Docker Desktop runs (Settings → General → "Start Docker
Desktop when you sign in").

Docker Desktop is free for personal use, education and small businesses (fewer than 250 employees
and less than USD 10 million annual revenue); larger companies need a paid Docker subscription — or
use Docker Engine in WSL2 (below), which is free.

**Windows Server**: Docker Desktop is not supported there, and the Docker Engine on Windows Server
runs Windows containers only (`docker info --format "{{.OSType}}"` prints `windows`), which cannot
run GoEasyERP. Use Docker Engine in WSL2 (Windows Server 2022/2025) or a Linux VM in Hyper-V (any
version; better for a server several people use):

```bash
# in Ubuntu (wsl --install -d Ubuntu, then restart) or in the Linux VM
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker $USER   # log out and in again
curl -fsSL https://raw.githubusercontent.com/hansjlachmann/goeasyerp/main/scripts/goeasyerp.sh | sh
```

## Other computers

GoEasyERP answers on this computer only. For other computers set in `.env`:

```
GOEASYERP_BIND=0.0.0.0
GOEASYERP_ORIGIN=http://<computer name>:8000
```

then run `docker compose up -d` in the folder and open port 8000 in the firewall (with Docker Engine
in WSL2 Windows also needs a port forwarding to WSL — `netsh interface portproxy` —, which a Linux
VM does not). `GOEASYERP_PORT` changes the port.

## More guides

- Step-by-step guides with pictures: [Windows](https://goeasyerp.org/docs/installation-windows/), [Linux and macOS](https://goeasyerp.org/docs/installation-linux-macos/), [Kubernetes](https://goeasyerp.org/docs/installation-kubernetes/)
- Server installation with HTTPS and backups: [operations.md](operations.md)
