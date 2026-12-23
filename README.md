# rtc2rec

rtc2rec records camera streams to local MP4 files and plays them back in your browser. Record one camera around the clock and another only when it detects motion.

rtc2rec is a fork of [go2rtc](https://github.com/AlexxIT/go2rtc). See the original project for [supported cameras and input protocols](https://github.com/AlexxIT/go2rtc#streaming-input), [restreaming options](https://github.com/AlexxIT/go2rtc#streaming-output), <a name="codecs-filters"></a>[codec filters](https://github.com/AlexxIT/go2rtc#codecs-filters), and <a name="two-way-audio"></a>[two-way audio](https://github.com/AlexxIT/go2rtc#two-way-audio).

## Contents

- [Home page](#home-page)
  - [Live video and camera status](#live-video-and-camera-status)
  - [Camera actions](#camera-actions)
  - [Recording status and controls](#recording-status-and-controls)
- [rtc2rec and go2rtc compared](#rtc2rec-and-go2rtc-compared)
- [Terms and definitions](#terms-and-definitions)
- [Architecture](#architecture)
  - [Recorder](#recorder)
  - [Archive browser](#archive-browser)
  - [Built-in player](#built-in-player)

## Home page

[![Desktop and mobile camera cards. Camera 01 is waiting for motion and Camera 02 is recording continuously.](website/public/images/rtc2rec-cameras.png)](website/public/images/rtc2rec-cameras.png)

Camera cards sit side by side on wide screens and stack on phones. Each card shows the recording status after the camera name and the recording controls below the action icons. Select the image to enlarge it.

The screenshots use sample camera names. Private settings are hidden and video is blurred.

### Live video and camera status

Select a camera name to watch it live. To watch several cameras together, check their boxes or use the checkbox next to **Cameras** to select all. Choose which playback modes to allow (WebRTC, MSE, HLS or MJPEG), then select **Stream** above the cards. Selecting cameras for viewing leaves recording unchanged.

The dot before each camera name shows **camera status**. While the page is open, the server checks for video about every 30 seconds, even when nobody is watching or recording.

- **Green · Online** means the server received video.
- **Red · Offline** means the server could not receive video.
- **Gray · Checking** means the result is pending.

### Camera actions

The icons below each camera name appear in this order.

| Icon | Action |
| --- | --- |
| **stream** | Watch live video, just like selecting the camera name. |
| **records** | Open this camera’s [archive](#archive-browser) in a new tab. |
| **links** | Get links to the stream. |
| **info** | Inspect the stream’s current sources and connections. |
| **probe** | Check available media tracks and ONVIF support. |
| **delete** | Remove the stream from the configuration. Type its name to confirm. |

### Recording status and controls

On the camera card, select **Full record** or **Motion detect only**. Clear the selected mode to stop recording. If motion detection becomes unavailable while motion mode is enabled, use **Stop motion recording**.

The **recording status** badge updates automatically about once a second. In motion mode, **Waiting** changes to **Recording** when motion triggers a clip and returns to **Waiting** when the clip ends. **Off** means recording is disabled. The badge also shows **Saving** while a change is pending and reports recording or ONVIF errors.

The badge is read-only. To change [recording settings](#recorder), open **Record** in the top menu and select **Configure** next to the camera.

## rtc2rec and go2rtc compared

Both projects stream live video. This table compares the built-in features of rtc2rec with [go2rtc at revision d9f8b7a](https://github.com/AlexxIT/go2rtc/tree/d9f8b7ab499831d312135a34bd5ed6d03cd776dc).

| Feature | rtc2rec | go2rtc |
| --- | --- | --- |
| Home page | Select a camera name to watch live. Open the archive, use other tools and change recording modes on the same card. | Select streams with checkboxes and open tools through text links. |
| Camera and recording status | Checks for video even on idle cameras. Shows recording status separately. | The [online column](https://github.com/AlexxIT/go2rtc/blob/d9f8b7ab499831d312135a34bd5ed6d03cd776dc/www/index.html) counts stream consumers. An idle camera can show zero. |
| Local web interface | Serves the editor, player libraries, connection map, QR code generator, icons and manifest from the recorder itself. | Some pages load libraries from a CDN and icons from go2rtc.org. |
| Continuous recording | Records around the clock, even with no viewers. Automatically splits each camera’s stream into MP4 clips. | Can [record to a single file](https://github.com/AlexxIT/go2rtc/blob/d9f8b7ab499831d312135a34bd5ed6d03cd776dc/internal/app/README.md#recording) or [capture MP4 on request](https://github.com/AlexxIT/go2rtc/blob/d9f8b7ab499831d312135a34bd5ed6d03cd776dc/internal/mp4/README.md#record-from-h264-or-h265-camera). Automatic file rotation requires external tools. |
| ONVIF motion recording | Camera events trigger recording. Choose how much footage to keep before the trigger and after the last event. | Supports ONVIF camera discovery. No built-in motion-triggered recorder. |
| Recording history | Browse each camera’s clips by date and hour, preview them and download MP4 files. | No built-in recording archive or calendar browser. |
| Archive player | See elapsed time and duration, drag the progress bar and seek within a clip while it is still growing. | The live viewer has no recording timeline. |
| Retention (TTL) | Automatically removes expired, completed clips every hour. The default is seven days. | Storage and cleanup are managed outside go2rtc. |
| [Docker image](docker/README.md) | A **scratch** image with the recorder binary and CA certificates. No shell, package manager or FFmpeg. | The default Alpine image includes Python, FFmpeg and shell tools. A separate slim image omits FFmpeg. |

The rtc2rec interface loads without internet access. Cameras must still be reachable. WebRTC and WebTorrent may contact external STUN servers or trackers.

The minimal Docker image works with direct H.264 and H.265 streams. For transcoding or FFmpeg sources, use an installation with FFmpeg.

## Terms and definitions

- A **stream** is a named video source in go2rtc. Recording requires H.264 or H.265 video.
- A **motion event** is a notification from the camera’s own motion detector. Motion recording requires a camera that supports ONVIF PullPoint subscriptions and reports motion events.
- The **archive** is the folder where rtc2rec stores each stream’s recordings by year, month, day, and hour.

## Architecture

The recorder takes a configured stream and writes MP4 clips to the archive according to the camera’s recording mode. In motion mode, the recorder buffers recent footage so the clip can include what happened before the trigger.

The archive browser shows timestamped previews for the hour you select. Open a preview to watch the clip in the built-in player or download it.

```text
Stream + optional motion events
  |
  v
Recorder
  | MP4 clips
  v
Archive browser
  | Selected clip
  v
Built-in player
  |
  v
Playback or download
```

### Recorder

Open **Record** at **/record.html** and set **Archive root** to an absolute path the service can write to.

**Retention (hours)** sets one limit for all cameras. The default is **24\*7** (168 hours, or 7 days). Enter a number such as **48** or an arithmetic expression such as **24\*30**. The field accepts parentheses and shows the result in hours and days. Enter **0** to disable automatic cleanup.

Select **Save defaults** to apply the settings. Changing retention alone does not interrupt recording.

Every hour, rtc2rec deletes completed MP4 clips older than the retention limit and removes empty hour, day, month, and year folders. It measures each clip’s age from the last write to the file and skips active recordings and links. **A shorter retention period also applies to existing clips at the next cleanup.**

Choose **Configure** next to a camera, pick a mode, and select **Save camera**.

| Mode | When the recorder saves video | Settings |
| --- | --- | --- |
| **Full record** | At all times. A new file starts at the first keyframe at or beyond the target duration. | **File duration** defaults to 10 minutes. |
| **Motion detect only** | When the camera reports motion. Each new event resets the **After last motion** timer. | **Before motion** and **After last motion** each default to 10 seconds. |
| **Off** | Recording stops. | Global retention still applies to existing clips. |

**Motion detect only** becomes available after rtc2rec successfully subscribes to the camera’s motion events. If discovery fails, enter the camera’s ONVIF address and credentials, save the settings, and select **Probe saved settings**.

You can override the file duration and motion intervals for each camera. Leave a field blank to inherit its default.

[![Recording settings with 14-day retention, per-camera interval overrides and ONVIF controls](website/public/images/rtc2rec-settings.png)](website/public/images/rtc2rec-settings.png)

### Archive browser

Choose the year, month, day, and hour in the server’s local time. Previews show the start time for continuous clips and the trigger time for motion clips. A **Recording** badge marks a file still being written.

Use the links above the previews to go back to the camera, year, month or day.

[![Archive path and three blurred clip previews with timestamps](website/public/images/rtc2rec-archive.png)](website/public/images/rtc2rec-archive.png)

### Built-in player

Select a preview to play the clip. The **progress bar** tracks playback, and the timer in the upper left shows elapsed time and total duration. Drag the slider to jump to another point in the recording. For a clip still being recorded, the duration grows as new video becomes available.

Use the browser controls to pause, adjust the volume, or switch to full screen. Playback requires browser support for the recorded video codec.

Use the download button above the playback controls to save the MP4. For an ongoing recording, the download includes all complete fragments available at the time of the request. Recording continues uninterrupted.

[![Built-in player at 7 seconds of a 20-second clip, with the progress bar, playback controls and MP4 download button](website/public/images/rtc2rec-player.png)](website/public/images/rtc2rec-player.png)
