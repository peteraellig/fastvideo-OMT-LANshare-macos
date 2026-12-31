# FastVideo OMT LANshare for macOS

Also available as a **[Windows version](https://github.com/peteraellig/fastvideo-OMT-LANshare)**.

**Version 0.1.0.25** &middot; Apple silicon &middot; macOS 14 or later

Watch **OMT** and **NDI** sources in Safari on an iPad, or in any browser, in the local network, with low latency over
WebRTC.

![FastVideo OMT LANshare for macOS showing browser addresses, stream settings and three detected sources](screenshot.png)

## Use

1. Open **FastVideo OMT LANshare**. The window shows the setup page; closing it stops everything.
   macOS asks once whether the program may use the local network: **Allow**, otherwise it finds no sources.
2. On the iPad open `http://fastvideo-mac.local:8896/` or one of the other addresses shown, and tap a source.
3. **Settings**: name, port, access code, picture size, codec (H.264, H.265), frame rate, bandwidth, bit rates.

The Mac uses port 8896 and the name `fastvideo-mac`, the Windows version 8895 and `fastvideo`, so both can run in the
same network. If another device already has the name, the setup page says so.

In the bar of the player: sources, picture (full or proxy), sound on/off, audio pair 1/2 through 7/8 or one channel, full screen.
Each source is received and encoded once per picture choice, however many devices watch it.

## Differences from Windows

- Picture: Metal and VideoToolbox instead of Direct3D and NVENC/Quick Sync. No FFmpeg.
- Name in the network: the Bonjour service of macOS. It follows when the Mac gets another address.
- Firewall: macOS allows programs, not ports. The line shows its state, the button opens the system settings.
- Load line: macOS does not tell the load of the video encoder.
- In full screen the mouse pointer disappears together with the bar and comes back when it is moved.
- The Mac does not go to sleep while somebody watches.

Measured on a Mac mini M4: UHD 50p with H.264 or H.265 at full rate for one source (encoder 16 to 18 ms per picture,
so UHD 60p H.265 or two UHD 50p sources at once are too much); 1080p50 takes 5 to 6 ms.

NDI needs NDI Tools on this Mac. Settings and log: `~/Library/Application Support/FastVideo OMT LANshare`.
Use it in your own network only: the page is plain HTTP, picture and sound are encrypted (WebRTC).

## Build

Install Go 1.27 and Xcode Command Line Tools. Run `(cd server && go mod download)` once to cache dependencies for the offline build.

`./build.sh` builds `bin/`, `./build-app.sh` the app (`--identity "Developer ID Application: Name (TEAMID)" --dmg --notarize`, `--install`).
macOS 14 or later, Apple silicon. Test source with eight tones:
`bin/fvb-media --test-sender SECONDS WIDTH HEIGHT FPS [interlaced]`.

## License

[BSD Zero Clause License](LICENSE) &middot; [Third-party notices](licenses/THIRD-PARTY-NOTICES.txt)
