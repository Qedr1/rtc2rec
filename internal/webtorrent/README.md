# WebTorrent

> [!NOTE]
> This section needs some improvement.

## WebTorrent Client

[`new in v1.3.0`](https://github.com/AlexxIT/go2rtc/releases/tag/v1.3.0)

This source can get a stream from another go2rtc via [WebTorrent](https://en.wikipedia.org/wiki/WebTorrent) protocol.

### Client Configuration

```yaml
streams:
  webtorrent1: webtorrent:?share=huofssuxaty00izc&pwd=k3l2j9djeg8v8r7e
```

## WebTorrent Server

[`new in v1.3.0`](https://github.com/AlexxIT/go2rtc/releases/tag/v1.3.0)

This module supports:

- Share any local stream via [WebTorrent](https://webtorrent.io/) technology
- Get any [incoming stream](../webrtc/README.md#ingest-browser) from PC or mobile via [WebTorrent](https://webtorrent.io/) technology
- Get any remote go2rtc source via [WebTorrent](https://webtorrent.io/) technology

rtc2rec serves the viewer from its own **webtorrent/** directory. Recipients need access to that page and any required login. Use HTTPS for remote access because the browser uses Web Crypto. The tracker and [WebRTC](../webrtc/README.md) still need network connectivity.

Open the stream links page in rtc2rec to generate a temporary link. It expires when rtc2rec restarts.

### Server Configuration

You can create permanent links in the rtc2rec config:

```yaml
webtorrent:
  shares:
    super-secret-share:  # share name, should be unique among all go2rtc users!
      pwd: super-secret-password
      src: rtsp-dahua1   # stream name from streams section
```

Example link for a server at **recorder.example.org**

`https://recorder.example.org/webtorrent/#share=02SNtgjKXY&pwd=wznEQqznxW&media=video+audio`
