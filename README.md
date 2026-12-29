# corsair-headphone-utility

Control Corsair wireless headsets on Linux from the command line or a system tray icon.

## Supported headsets

Headsets using Corsair's Bragi HID protocol, connected through their USB receiver or by cable:

- VIRTUOSO, VIRTUOSO SE, VIRTUOSO XT
- VIRTUOSO MAX WIRELESS (including the Xbox variant)
- HS55 WIRELESS, HS55 WIRELESS CORE, HS65 WIRELESS
- HS80, HS80 MAX WIRELESS (including Xbox and SS variants), HS80 V2 MAX WIRELESS
- VOID WIRELESS V2, VOID MAX WIRELESS (including the Xbox variant)

| Setting | Models |
|---|---|
| Battery level and charging state | all |
| Sidetone level | all except HS55 WIRELESS CORE |
| Automatic sleep timer | all except HS55 WIRELESS CORE |
| Noise cancelling (off, on, transparency) | VIRTUOSO MAX WIRELESS |
| Mic indicator light | VIRTUOSO MAX WIRELESS |
| Lights off / restore | VIRTUOSO MAX WIRELESS, VOID MAX WIRELESS, VOID WIRELESS V2 (models with a hardware profile) |

## Install

### Debian and Ubuntu

```bash
sudo apt install ./corsair-headset_<version>_amd64.deb
```

The package installs the binary, the udev rules that give the logged-in user access to the
headset, a menu entry for the tray icon, and an autostart entry in `/etc/xdg/autostart` that
starts the tray icon with every desktop session. Installing or upgrading the package also starts
the tray icon in desktop sessions that are already running, replacing an older version, and
removing it stops them. To stop it starting at login, turn it off in the desktop's autostart
settings (Xfce: Session and Startup, Application Autostart).

Only one tray icon runs per session; starting another reports that it is already running.

### From source

Requires Go 1.27 or later, GNU make and bash.

```bash
make
sudo make install
sudo udevadm control --reload
sudo udevadm trigger
```

`make install` puts the binary in `/usr/local/bin` and the udev rules in `/etc/udev/rules.d`;
override with `PREFIX`, `UDEVDIR` and `DESTDIR`.

## Usage

```bash
corsair-headset list
corsair-headset status
corsair-headset set noise-cancelling transparency
corsair-headset set sidetone 40
corsair-headset set mic-indicator off
corsair-headset set sleep 15
corsair-headset set lights off
corsair-headset set lights on
corsair-headset get BatteryChargeLevel
corsair-headset profile
corsair-headset file 0x11
```

`-device /dev/hidrawN` selects a device when more than one is connected. `-debug` logs every HID
report sent and received to standard error.

Settings are written in host-controlled mode, which the headset requires for writes, and the
headset and receiver are returned to their previous mode afterwards. Enabling sidetone turns
noise cancelling off, and enabling noise cancelling or transparency mutes sidetone.

### Lighting

The headset plays the lighting stored in its hardware profile whenever no software controls it.
`set lights off` replaces the lighting of the active hardware profile with a single black layer,
so the lights stay off after this program exits and across power cycles. The replaced profile
files are saved to `~/.local/state/corsair-headset/` (or `$XDG_STATE_HOME/corsair-headset/`)
first, and `set lights on` writes them back. Every file written is read back and compared; on a
mismatch the original files are restored.

`profile` prints the device's file listing and the hardware profiles stored in the headset, with
every file in hexadecimal and decoded where the format is known. `file ID` prints any single file.

## Tray icon

`corsair-headset tray` shows a headset icon whose earcups show the battery level, with a menu
for the settings above. It uses the
StatusNotifierItem protocol, shown by the Xfce Status Tray plugin, KDE Plasma, and GNOME with
the AppIndicator extension.

Start it with the desktop session:

```bash
install -D -m 0644 packaging/corsair-headset-tray.desktop ~/.config/autostart/corsair-headset-tray.desktop
```

## Development

| Target | Action |
|---|---|
| `make` | check formatting, vet, lint (staticcheck, shellcheck), test, build `bin/corsair-headset` |
| `make dist` | linux amd64 and arm64 binaries, udev rules, `.deb` packages and `SHA256SUMS` in `dist/` |
| `make deb` | `.deb` packages only |
| `make help` | list all targets |

`make dist` and `make deb` require `dpkg-deb`. The version comes from `git describe`; set
`VERSION` to override it.

## Releases

CI builds and tests every push and pull request and keeps the `dist/` output as a build artifact.
Pushing a semantic version tag without a `v` prefix, such as `1.2.0`, publishes a GitHub release
with the `dist/` files. Tags with a pre-release suffix, such as `1.2.0-rc.1`, are published as
pre-releases.
