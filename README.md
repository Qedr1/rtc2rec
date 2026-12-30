# rtc2rec

rtc2rec is a self-hosted camera streaming and recording system. It brings supported camera streams to any device with a compatible browser, including iPhone, iPad and desktop browsers. It can detect motion through a camera's ONVIF events, record continuously or only around motion, and browse and play the video archive in a convenient web interface.

rtc2rec is a fork of [go2rtc](https://github.com/AlexxIT/go2rtc). See the original project for [supported cameras and input protocols](https://github.com/AlexxIT/go2rtc#streaming-input), [restreaming options](https://github.com/AlexxIT/go2rtc#streaming-output), <a name="codecs-filters"></a>[codec filters](https://github.com/AlexxIT/go2rtc#codecs-filters), and <a name="two-way-audio"></a>[two-way audio](https://github.com/AlexxIT/go2rtc#two-way-audio).

## Contents

- [Home page](#home-page)
  - [Live video and camera status](#live-video-and-camera-status)
  - [Cameras network map](#cameras-network-map)
- [Video recording and playback](#video-recording-and-playback)
  - [Recording settings](#recording-settings)
  - [Recording modes and status](#recording-modes-and-status)
  - [Retention](#retention)
  - [Archive browser](#archive-browser)
  - [Built-in player and download](#built-in-player-and-download)
- [Log page](#log-page)
- [What rtc2rec adds to go2rtc](#what-rtc2rec-adds-to-go2rtc)
- [License](#license)
- [Terms and definitions](#terms-and-definitions)
- [Architecture](#architecture)
  - [Live viewing](#live-viewing)
  - [Recording](#recording)
  - [Archive playback](#archive-playback)

## Home page

[![Home page showing Camera 01 waiting in motion mode and Camera 02 recording continuously, with a narrow browser view](website/public/images/rtc2rec-cameras.png)](website/public/images/rtc2rec-cameras.png)

The screenshot uses test camera names. Camera 01 is waiting in motion mode and Camera 02 is recording continuously. The badge after each camera name shows its [recording status](#recording-modes-and-status). Select the image to enlarge it.

The screenshot uses test camera names and does not expose private camera settings.

### Live video and camera status

Select a camera name to watch it live. To watch several cameras together, check their boxes or use the checkbox next to **Cameras** to select all, then select **Stream** above the cards. The browser chooses the available playback path automatically. Select **Map** next to **Cameras** to open the active stream topology in a dialog. Selecting cameras for viewing leaves recording unchanged.

The dot before each camera name shows **camera status**. While the page is open, the server checks for video about every 30 seconds, even when nobody is watching or recording.

- **Green · Online** means the server received video.
- **Red · Offline** means the server could not receive video.
- **Gray · Checking** means the result is pending.

### Cameras network map

Select **Map** next to **Cameras** to open the active stream topology in a modal. The graph shows active sources, processing nodes and browser viewers. It updates while the dialog is open, and you can pan or zoom to inspect connections. The map is informational and does not change stream or recording settings.

[![Dark camera network map showing camera sources, codec and transport nodes, and iPhone and desktop viewers](website/public/images/rtc2rec-map.png)](website/public/images/rtc2rec-map.png)

## Video recording and playback

To start recording, set the archive folder and choose a mode for each camera. To watch an existing clip, go straight to the [archive browser](#archive-browser).

<a name="recorder"></a>

### Recording settings

Open **Config** (`/config.html`). **Configuration file** appears only when you sign in as `admin`.

[![Config with Recording settings, the admin-only Configuration file editor and Add a camera](website/public/images/rtc2rec-config.png)](website/public/images/rtc2rec-config.png)

1. Expand **Recording settings**. The **Storage** block contains **Archive root** and **Retention (hours)**. Changing the archive root leaves existing clips in their original folder.
2. Set **File duration (minutes)** in **Full record**. Set **Before motion (seconds)** and **After last motion (seconds)** in **Motion Detect Records**. Select **Save defaults**.
3. Select **Configure** next to a camera and choose a [recording mode](#recording-modes-and-status). Leave interval fields blank to inherit the defaults or enter values for this camera. Select **Save camera**.

If **Motion detect only** is missing, enter the camera’s **ONVIF address**, **Username** and **Password** under **Configure**. Select **Save camera**, then **Probe saved settings**. Once rtc2rec subscribes to the camera’s ONVIF motion events, choose **Motion detect only** and save the camera settings.

[![Recording settings with 14-day retention, per-camera interval overrides and ONVIF controls](website/public/images/rtc2rec-settings.png)](website/public/images/rtc2rec-settings.png)

<a name="recording-status-and-controls"></a>

### Recording modes and status

On the home page, select **Full record** or **Motion detect only** below the camera’s action icons. Clear the selected checkbox to stop recording. If motion detection becomes unavailable while motion mode is active, select **Stop motion recording**.

| Mode | When rtc2rec saves video | Interval settings |
| --- | --- | --- |
| **Full record** | Records continuously, even with no viewers. A new clip starts at the first keyframe at or after the target duration. | Default **File duration** is 10 minutes. Each camera can override it. |
| **Motion detect only** | Saves buffered video from before the trigger and continues after it. Each new positive ONVIF event restarts the **After last motion** timer. | Values configured in **Motion Detect Records**. Each camera can override them. |
| **Off** | Stops recording. Existing clips remain subject to retention. | None |

Motion recording opens a clip when the camera reports a positive ONVIF motion event. It includes the configured **Before motion** buffer. Each subsequent positive event extends the same clip by restarting **After last motion**. The clip closes after that timer expires without another positive event. The recorder uses the camera's ONVIF events and does not create motion events from video pixels.

The read-only badge updates about once a second. **Saving** means a change is pending. **Off** means recording is disabled. In motion mode, the badge changes from **Waiting** to **Recording** when motion triggers a clip, then returns to **Waiting** when the clip ends. Recording and ONVIF errors appear in the same badge.

### Retention

Under **Config** → **Recording settings**, **Retention (hours)** sets one limit for all cameras. The default is **24\*7** (168 hours, or 7 days). The screenshot above shows **336** hours (14 days).

Enter a number or an expression such as **24\*30**. The field accepts parentheses and previews the result in hours and days. Enter **0** to disable automatic cleanup. Apply the change with **Save defaults**. Changing retention alone does not interrupt recording.

**Shortening retention also affects existing clips at the next hourly cleanup.** rtc2rec deletes completed MP4 clips whose last write is older than the limit, then removes empty hour, day, month and year folders. It skips active recordings and links.

### Archive browser

Select **records**, the second icon on a camera card. The archive opens in a new tab at the latest hour with recordings. Times use the server’s local time.

Choose a **Year**, **Month**, **Day** or **Hour** in the horizontal navigation rows. Each row shows only periods with recordings. Selecting a period opens its latest available hour and updates the previews without reloading the page. Copy the page address to reopen that hour, or use your browser’s Back and Forward buttons to revisit earlier selections.

The archive browser is served at `/archive.html`. Previews show the clip start time for continuous recordings and the trigger time for motion recordings, together with the clip duration. A **Recording** badge marks a clip still being written.

[![Garage archive with Year, Month, Day and Hour rows. The selected hour is 17:00 on 23 December 2026.](website/public/images/rtc2rec-archive.png)](website/public/images/rtc2rec-archive.png)

The archive hides **Year** when only one year has recordings. It hides **Month** when only one month in the selected year has recordings. The full date and hour stay visible above the rows.

[![Compact archive with only Day and Hour rows for December 2026.](website/public/images/rtc2rec-archive-compact.png)](website/public/images/rtc2rec-archive-compact.png)

<a name="built-in-player"></a>

### Built-in player and download

Select a preview to open the player over the archive. The timer at the top left shows elapsed time and total duration. Drag the progress bar to seek. If recording is still in progress, the duration grows as new video becomes available. Use the browser controls to pause, adjust the volume or switch to full screen. Playback requires browser support for the recorded video codec.

Select the **download** icon above the playback controls to save the MP4. For an ongoing recording, the download includes all complete fragments available at the time of the request. Recording continues uninterrupted.

[![Built-in player at 7 seconds of a 21-second clip, with the progress bar, playback controls and MP4 download button](website/public/images/rtc2rec-player.png)](website/public/images/rtc2rec-player.png)

## Log page

The **Log** page is available only to the `admin` account. It lists structured records with their time, level and message. **Search** matches text in the record content. **Filter by date** applies an inclusive local date and time range. **Reverse Log Order: ON** shows the newest records first. Web activity records include the client IP address and authenticated user. The active log threshold comes from the server configuration, so the page does not select a log level.

Info records cover user navigation, changing button actions and the successful authentication event. WebSocket handshakes, transport messages and service requests are recorded at Debug. A successful browser authentication session is reused by the camera WebSocket connections on the same origin.

[![The Log page showing structured records and the date filter control](website/public/images/rtc2rec-log_T35.png)](website/public/images/rtc2rec-log_T35.png)

[![The Log page showing records inside an applied date and time range](website/public/images/rtc2rec-log-filter_T35.png)](website/public/images/rtc2rec-log-filter_T35.png)

The second screenshot shows records remaining inside the selected inclusive date and time range.

<a name="rtc2rec-and-go2rtc-compared"></a>

## What rtc2rec adds to go2rtc

- Continuous recording with automatic MP4 file rotation.
- Motion-triggered recording via ONVIF with adjustable intervals before the trigger and after the last event.
- Automatic cleanup of completed recordings after the retention period.
- Archive navigation by year, month, day and hour.
- Clip previews with timestamps and duration.
- A built-in archive player with seeking and MP4 downloads.
- Playback while a clip is still being recorded.
- A same-origin browser authentication session reused by camera WebSocket connections.
- Responsive camera cards with recording controls and status indicators.
- An admin-only Log page with content search and inclusive date and time filtering.
- Newest-first Log rows with authenticated web activity, client IP addresses and login names.
- Info-level user navigation and button actions with WebSocket transport diagnostics at Debug.
- A camera-aware `/api/health` endpoint that reports healthy only when every configured stream has video.
- Camera availability checks even when no one is watching.
- A self-hosted web interface with all assets bundled in the recorder.
- A minimal [Docker image](docker/README.md) for direct H.264 and H.265 streams.

## License

The main `rtc2rec` work is licensed under the [GNU General Public License, version 3 or any later version](LICENSE). The original upstream MIT notice is preserved in [LICENSE-MIT](LICENSE-MIT). Bundled and imported components retain their own notices, including [JAAD](pkg/aac/LICENSE.jaad), [G.722](pkg/g722/LICENSE) and [bundled web assets](www/assets/LICENSES.txt).

## Terms and definitions

- A **stream** is a named video source in go2rtc. Recording requires H.264 or H.265 video.
- A **motion event** is a notification from the camera’s own motion detector. Motion recording requires a camera that supports ONVIF PullPoint subscriptions and reports motion events.
- The **archive** is the folder where rtc2rec stores each stream’s recordings by year, month, day, and hour.

## Architecture

rtc2rec starts with a configured stream. The stream module serves independent consumers, so a browser can watch live while the recorder writes the same source. Motion mode adds ONVIF events that decide when buffered frames become a clip.

Archive playback starts after a clip is selected. The archive browser finds calendar periods and clip entries. The built-in player reads complete fragments from a finished or growing MP4, exposes a timeline and seeking, then sends media through WebRTC, MSE or HLS or returns an MP4 download.

```mermaid
flowchart LR
    stream["Configured stream"]
    motion["Optional ONVIF motion events"]
    viewer["Browser viewer"]
    live["WebRTC / MSE / HLS / MJPEG"]
    recorder["Recorder consumer"]
    archive["MP4 archive"]
    browser["Archive browser"]
    player["Built-in player"]
    playback["WebRTC / MSE / HLS"]
    download["MP4 download"]

    stream -->|subscribe| viewer
    viewer -->|deliver| live
    stream -->|consume| recorder
    motion -->|trigger| recorder
    recorder -->|write| archive
    archive -->|select| browser
    browser -->|open| player
    player -->|play| playback
    player -->|save| download
```

### Live viewing

The browser viewer requests a configured stream from the stream module. `video-stream.js` negotiates the available media mode and displays live video through WebRTC, MSE, HLS or MJPEG. Closing the viewer removes that consumer while the configured stream remains available to other consumers.

### Recording

The recorder subscribes to the same configured stream as another consumer. Full recording opens a clip at a video keyframe and rotates it at the configured duration. Motion recording keeps a prebuffer, opens the clip on a positive ONVIF event and resets the after-motion deadline for each subsequent positive event. The recorder writes the resulting MP4 fragments into the archive.

### Archive playback

The archive browser requests the available calendar periods and clips for one camera. Selecting a clip opens it in the built-in player. The player reads the clip timeline, supports seeking and plays through WebRTC, MSE or HLS. A download request returns the MP4 file directly, including the complete fragments available from a growing recording.
