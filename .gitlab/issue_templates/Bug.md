<!--
Reached from https://aria.fm/support, which is also the <url type="bugtracker">
in packaging/flatpak/fm.aria.Client.metainfo.xml — so this is the form behind
the "Report an Issue" button in KDE Discover and GNOME Software.

Fill in what you can. A report missing some of this is still worth filing.
-->

### What happened

<!-- What you saw, in a sentence or two. -->

### What you expected instead

### Steps to reproduce

1.
2.
3.

### Version and install source

<!--
Where to find the version:
  In the app:  Settings ▸ About
  Flatpak:     flatpak info fm.aria.Client
  Arch/AUR:    pacman -Qi aria-fm
  Fedora:      rpm -q aria-fm
  Debian:      dpkg -s aria-fm

aria-server takes no flags, so `aria-server --version` will not tell you —
it just starts the server (aria.fm-1rwk).
-->

- aria.fm version:
- Installed from: <!-- Flathub / AUR / Fedora COPR / apt / AppImage / tarball / built from source -->

### System

<!-- On Linux, `inxi -Sxx` or the contents of /etc/os-release covers most of this. -->

- OS and version:
- Desktop and session: <!-- e.g. GNOME 49 on Wayland, KDE Plasma 6 on X11 -->
- Audio server: <!-- PipeWire / PulseAudio, and `pactl info | head -3` if unsure -->

### Logs

<!--
The sidecar's output is where playback, sign-in and MPRIS failures show up.

  Flatpak:  flatpak run fm.aria.Client
  Others:   run aria.fm from a terminal

Paste the output between the backticks. Please remove any line containing an
access token or refresh token before posting — they grant access to your
Spotify account.
-->

```
```

/label ~bug
