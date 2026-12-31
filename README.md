# FastVideo OMT LANshare for macOS

Also available as a **[Windows version](https://github.com/peteraellig/fastvideo-OMT-LANshare)**.

Watch **OMT** and **NDI** sources in a browser on an iPad, phone or computer. Only the Mac running LANshare needs the app. Several viewers can watch at once, switch sources independently and choose their own audio channels.

## Download

**[Download FastVideo OMT LANshare 0.1.0.25 for macOS (.dmg)](https://github.com/peteraellig/fastvideo-OMT-LANshare-macos/releases/download/v0.1.0.25/FastVideo-OMT-LANshare-0.1.0.25-macOS.dmg)**

Apple silicon &middot; macOS 14 or later &middot; [Release notes](https://github.com/peteraellig/fastvideo-OMT-LANshare-macos/releases/tag/v0.1.0.25) &middot; [SHA-256 checksum](https://github.com/peteraellig/fastvideo-OMT-LANshare-macos/releases/download/v0.1.0.25/FastVideo-OMT-LANshare-0.1.0.25-macOS.dmg.sha256)

![FastVideo OMT LANshare for macOS showing browser addresses, stream settings and three detected sources](screenshot.png)

## Installation

1. Open `FastVideo-OMT-LANshare-0.1.0.25-macOS.dmg` and drag **FastVideo OMT LANshare** to **Applications**.
2. Eject the disk image and launch the app from **Applications**. Allow local network access when macOS asks.
3. For NDI, install [NDI Tools](https://ndi.video/tools/) on the Mac. OMT works without it.

To check the download, save the DMG and its checksum in the same folder and run this command there in Terminal.

```sh
shasum -a 256 -c FastVideo-OMT-LANshare-0.1.0.25-macOS.dmg.sha256
```

## Getting started

1. Connect the Mac to the same local network as your OMT and NDI sources. Keep the setup window open. Closing it stops LANshare.
2. On a viewing device, open `http://fastvideo-mac.local:8896/` or one of the addresses shown in the setup window. Tap a source to start playback.
3. Use the player bar to change sources, select audio, switch picture quality or enter full screen. In **Settings** on the Mac, you can change the network name, port, access code and video settings.

Use LANshare on a trusted local network. WebRTC encrypts the video and audio, but the web page uses plain HTTP. The Windows version defaults to `fastvideo.local:8895`, so both servers can run on the same network.

## How it works

The Mac discovers sources on the LAN. When a viewer selects a source, the native media worker receives it, processes the picture with Metal and encodes it with VideoToolbox. The Go server streams it to the browser over WebRTC. Viewers watching the same source at the same quality share one encode. The Mac stays awake while viewers are connected.

- **Video settings on the Mac.** Choose H.264 or H.265, a maximum output size of Proxy (640x360), 720p, 1080p or UHD, and a low, normal or high bandwidth setting. Smaller sources keep their original size.
- **Proxy mode in the browser.** On a weak connection, select **Proxy** in the picture menu for up to 640x360 at up to 25/30 fps. Each device chooses its own picture quality.
- **Audio selection in the browser.** Each viewer can listen to a stereo pair (1/2, 3/4, 5/6 or 7/8) or play one of the eight input channels through both speakers.

## Video encoding and performance

On a Mac mini M4, one UHD 50p stream encoded at full frame rate in H.264 or H.265. Encoding took 16 to 18 ms per frame at UHD 50p and 5 to 6 ms at 1080p50. Two UHD 50p streams or one UHD 60p H.265 stream exceeded the capacity of that test system. End-to-end delay also depends on the network and viewing device.

### Video bitrate

You can edit the Normal targets for each codec and size in **Settings**. The factory defaults are shown below.

| Codec | Proxy | 720p | 1080p | UHD |
| --- | ---: | ---: | ---: | ---: |
| H.264, Normal | 2 Mbit/s | 8 Mbit/s | 10 Mbit/s | 30 Mbit/s |
| H.265, Normal | 1.5 Mbit/s | 6 Mbit/s | 7 Mbit/s | 25 Mbit/s |

**Low** uses 50% of the Normal target, and **High** uses 175%.

## Build from source

Install Go 1.27 or later and Xcode Command Line Tools. Cache dependencies before running the offline build.

```sh
go -C server mod download all
./build.sh
./build-app.sh --dmg
```

The build runs `go vet` and the Go tests, writes the server and media worker to `bin/` and packages the app in `dist/`. To generate a test source with eight audio tones, run `bin/fvb-media --test-sender SECONDS WIDTH HEIGHT FPS [interlaced]`.

Settings and logs are in `~/Library/Application Support/FastVideo OMT LANshare`.

## License

[BSD Zero Clause License](LICENSE) &middot; [Third-party notices](licenses/THIRD-PARTY-NOTICES.txt)
