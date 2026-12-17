# Denali Deployment & Operations Guide

> English | [Português](deployment-PT.md) · [Architecture](architecture.md) · Back to [README](../README.md)

## Windows Server 2008 R2 & Windows 7

Denali targets Windows version 6.1 (**Windows Server 2008 R2** on the server and **Windows 7** or newer on teacher workstations) by cross-compiling static executables with Go 1.20.14 (`CGO_ENABLED=0`).

### 1. Build Windows Binaries

Run `winver` on the target Windows host to confirm the OS version, then build both Windows executables from source:

```bash
make build-windows
```

This produces `server/bin/denali.exe` and `client/bin/denali-client.exe`.

### 2. Configure Physical and Virtual Queues

1. Install the physical printer locally in Windows **Print Management** using its vendor driver and port, and leave it **unshared** so users cannot bypass the release server.
2. Open the Administration interface (`http://<server>:8081`) or Print Management to create the virtual queue (for example `Denali`) on port `NUL:` marked as **Shared**.
3. Ensure the virtual queue uses the same driver (or a compatible universal PCL 6 / PostScript driver) as the physical printer because Denali streams `RAW` spool bytes between queues.
4. Keep the virtual queue paused in Print Management so incoming print jobs wait for Denali instead of draining immediately to `NUL:`.
5. Map `\\<server>\<virtual-queue>` on workstation PCs (manually or via Group Policy).

### 3. Install and Run the Windows Service

Place `denali.exe` in a dedicated directory such as `C:\Program Files\Denali\`. All configuration, logs, and databases (`denali-settings.json`, `denali-accounts.json`, `denali-blocks.json`, `denali-quotas.json`, `denali-prints.jsonl`, `denali-archives/`, and `denali.log`) are stored next to `denali.exe`.

```bat
sc create PrintControlAgent binPath= "\"C:\Program Files\Denali\denali.exe\" --service" start= auto DisplayName= "Denali Print Control"
sc start PrintControlAgent
sc query PrintControlAgent
```

To stop or remove the service later:

```bat
sc stop PrintControlAgent
sc delete PrintControlAgent
```

Allow inbound firewall rules on `:8080` (`--listen`) for workstation subnets and restrict `:8081` (`--admin`) to IT administration hosts.

### 4. Deploy `denali-client.exe` on Teacher Workstations

Copy `client/bin/denali-client.exe` to teacher PCs and add a shortcut in Startup if desired.

- **Domain-joined Windows PCs**: `denali-client.exe` detects AD membership (`NetGetJoinInformation`), reads the logged-on `DOMAIN\user` (`GetUserNameEx`), and registers the session via `POST /api/domain` without prompting for a password.
- **Non-domain / Wi-Fi laptops**: `denali-client.exe` verifies server reachability first and prompts for AD credentials, transmitting the password once over `POST /api/login` and persisting only `server` and `user` in `%AppData%\denali\denali-client.json` (`0600`).

## Linux Server & Workstations

### 1. Prepare CUPS Queues and Directories

Install and configure the physical CUPS printer (unshared) and a shared virtual queue (`lpadmin`), ensuring `lpmove` can transfer jobs locally when both queues reside on the same CUPS server:

```bash
sudo mkdir -p /etc/denali /var/lib/denali
sudo chmod 0700 /etc/denali /var/lib/denali
sudo cp denali-settings.example.json /etc/denali/denali-settings.json
sudo chmod 0600 /etc/denali/denali-settings.json
```

See [denali-settings.example.json](../denali-settings.example.json) for the initial JSON structure.

### 2. Install the Binary and Systemd Service

Compile the Linux executables and install [denali.service](../server/deploy/denali.service):

```bash
make build-linux
sudo install -m 0755 server/bin/denali /usr/local/bin/denali
sudo install -m 0644 server/deploy/denali.service /etc/systemd/system/denali.service
sudo systemctl daemon-reload
sudo systemctl enable --now denali
```

Inspect logs with systemd or directly in `/var/lib/denali/denali.log`:

```bash
journalctl -u denali -f
```

### 3. Linux Desktop Client (`denali-client`)

Install `client/bin/denali-client` to `/usr/local/bin/denali-client` (or `~/.local/bin/`). A desktop session requires:

- A running D-Bus session bus (for `org.denali.Client` single-instance activation and `StatusNotifierItem` tray integration).
- A `StatusNotifierWatcher` host (built into KDE Plasma, XFCE, or provided on GNOME via the AppIndicator extension).
- Python 3 with GTK3 (`python3-gi`) or `zenity` for native connect, status, and held-job alert windows.

If no tray host is available, `denali-client` falls back to opening its native dialog directly.

## Active Directory, Quotas & Operations

### 1. First Sign-In and Password Rotation

1. Browse to `http://<server>:8081` and sign in as `owner` with initial password `denali`.
2. Open **Access**, set strong distinct passwords for both **Station password** and **Admin password**, verify listener addresses, date format (`iso`, `dmy`, `mdy`), language (`en` or `pt`), print log capture, and spool retention settings (`keep_files` / `keep_days`), then save.
3. Open **Printers**, select the virtual queue and physical destination printer, and save.

### 2. Configure LDAP / Active Directory Sync

Create a dedicated read-only AD service account with permission to search user objects. Under **Directory**:

1. Set **LDAP URL** (for example `ldap://dc.school.local:389` or `ldaps://dc.school.local:636`).
2. Set **Search base** (for example `DC=school,DC=local`).
3. Set **Bind DN** and **Password** (leaving password blank on later edits preserves the stored secret).
4. Optionally set **UPN domain** (when normalizing short usernames on simple bind) and **Required group** DN, plus **Sync interval** (defaults to `15` minutes).
5. Save and click **Sync now** to confirm the status badge turns **LDAP reachable** and **Synced**.

Successful syncs write `denali-accounts.json`; if the domain controller is temporarily unreachable, Denali continues evaluating jobs against the last synced snapshot.

### 3. Manage Blocks, Administrators, Quotas, and Print Records

Under **Users**:

- Block or unblock local accounts (`denali-blocks.json`).
- Promote AD accounts to server administrators (`Administrators` in `denali-settings.json`) so staff can manage Denali with their own directory credentials.
- Configure hierarchical page quotas (`All`, `Group`, `Account` with `day`, `week`, or `month` reset windows in `denali-quotas.json`).
- Review or terminate active workstation sessions (`/sessions/end`).

Under **Record**, filter printed history by user and date range, export `denali-prints.csv`, or download archived spool files when spool retention is enabled.

## Troubleshooting

- **Directory badge reports `LDAP did not answer` or `Sync failed`**: check TCP connectivity to ports `389`/`636`, verify bind DN credentials, and confirm TLS certificate trust when using `ldaps://`. Existing `denali-accounts.json` entries keep automatic release working until sync recovers.
- **Jobs remain held on the virtual queue**: inspect the held reason tag in the Release Station or Administration **Printers** view (`blocked`, `quota`, `missing`, `disabled`, `unsynced`), verify account status in **Users**, or check that the teacher workstation clock/session has not expired (`12h`).
- **Windows jobs print garbled output or disappear on `NUL:`**: confirm the virtual queue driver matches the physical printer's language (PCL 6 or PostScript) and verify the virtual queue is paused in Windows Print Management.
- **Linux tray icon does not appear**: ensure `DBUS_SESSION_BUS_ADDRESS` is set and a `StatusNotifierWatcher` is active in the desktop environment; verify `python3 -c "import gi"` or `which zenity` succeeds.
