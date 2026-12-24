# rtc2rec

rtc2rec is a self-hosted camera streaming and recording system. It brings supported camera streams to any device with a compatible browser, including iPhone, iPad and desktop browsers. It can detect motion through a camera's ONVIF events, record continuously or only around motion, and browse and play the video archive in a convenient web interface.

rtc2rec is a fork of [go2rtc](https://github.com/AlexxIT/go2rtc). See the original project for [supported cameras and input protocols](https://github.com/AlexxIT/go2rtc#streaming-input), [restreaming options](https://github.com/AlexxIT/go2rtc#streaming-output), <a name="codecs-filters"></a>[codec filters](https://github.com/AlexxIT/go2rtc#codecs-filters), and <a name="two-way-audio"></a>[two-way audio](https://github.com/AlexxIT/go2rtc#two-way-audio).

## Contents

- [Home page](#home-page)
  - [Live video and camera status](#live-video-and-camera-status)
  - [Camera actions](#camera-actions)
  - [Camera network map](#camera-network-map)
- [Video recording and playback](#video-recording-and-playback)
  - [Recording settings](#recording-settings)
  - [Recording modes and status](#recording-modes-and-status)
  - [Retention](#retention)
  - [Archive browser](#archive-browser)
  - [Built-in player and download](#built-in-player-and-download)
- [What rtc2rec adds to go2rtc](#what-rtc2rec-adds-to-go2rtc)
- [Terms and definitions](#terms-and-definitions)
- [Architecture](#architecture)
  - [Clip creation](#clip-creation)
  - [Period selection](#period-selection)
  - [Media delivery](#media-delivery)

## Home page

[![Annotated desktop and mobile home pages with every unique interactive control labeled. Map and Stream sit next to Cameras. Camera 01 is waiting for motion and Camera 02 is recording continuously.](website/public/images/rtc2rec-cameras.png)](website/public/images/rtc2rec-cameras.png)

Camera cards sit side by side on wide screens and stack on phones. The badge after each camera name shows its [recording status](#recording-modes-and-status). Select any screenshot to enlarge it.

The screenshots use sample camera names. Private settings are hidden and video is blurred.

### Live video and camera status

Select a camera name to watch it live. To watch several cameras together, check their boxes or use the checkbox next to **Cameras** to select all. Choose which playback modes to allow (WebRTC, MSE, HLS or MJPEG), then select **Stream** above the cards. Select **Map** next to **Cameras** to open the active stream topology in a dialog. Selecting cameras for viewing leaves recording unchanged.

The dot before each camera name shows **camera status**. While the page is open, the server checks for video about every 30 seconds, even when nobody is watching or recording.

- **Green · Online** means the server received video.
- **Red · Offline** means the server could not receive video.
- **Gray · Checking** means the result is pending.

### Camera actions

Hover over a card or move keyboard focus to one of its controls to highlight its border. In this example, **Garage** is highlighted.

[![A turquoise border highlights Garage between Front door and Garden.](website/public/images/rtc2rec-hover.png)](website/public/images/rtc2rec-hover.png)

The icons below each camera name appear in this order.

| Icon | Action |
| --- | --- |
| **stream** | Watch live video, just like selecting the camera name. |
| **records** | Open this camera’s [archive](#archive-browser) in a new tab. |
| **links** | Get links to the stream. |
| **info** | Inspect the stream’s current sources and connections. |
| **probe** | Check available media tracks and ONVIF support. |
| **delete** | Remove the stream from the configuration. Type its name to confirm. |

### Camera network map

Select **Map** next to **Cameras** to open the active stream topology in a modal. The graph shows active sources, processing nodes and browser viewers. It updates while the dialog is open, and you can pan or zoom to inspect connections. The map is informational and does not change stream or recording settings.

[![Dark camera network map showing camera sources, codec and transport nodes, and iPhone and desktop viewers](website/public/images/rtc2rec-map.png)](website/public/images/rtc2rec-map.png)

## Video recording and playback

To start recording, set the archive folder and choose a mode for each camera. To watch an existing clip, go straight to the [archive browser](#archive-browser).

<a name="recorder"></a>

### Recording settings

Open **Config** (`/config.html`). **Configuration file** appears only when you sign in as `admin`.

[![Config with Recording settings, the admin-only Configuration file editor and Add a camera](website/public/images/rtc2rec-config.png)](website/public/images/rtc2rec-config.png)

1. Expand **Recording settings** and set **Archive root** to an absolute path that rtc2rec can write to. Changing this path leaves existing clips in their original folder.
2. Review the [retention period](#retention), file duration and motion intervals. Select **Save defaults**.
3. Select **Configure** next to a camera and choose a [recording mode](#recording-modes-and-status). Leave interval fields blank to inherit the defaults or enter values for this camera. Select **Save camera**.

If **Motion detect only** is missing, enter the camera’s **ONVIF address**, **Username** and **Password** under **Configure**. Select **Save camera**, then **Probe saved settings**. Once rtc2rec subscribes to the camera’s ONVIF motion events, choose **Motion detect only** and save the camera settings.

[![Recording settings with 14-day retention, per-camera interval overrides and ONVIF controls](website/public/images/rtc2rec-settings.png)](website/public/images/rtc2rec-settings.png)

<a name="recording-status-and-controls"></a>

### Recording modes and status

On the home page, select **Full record** or **Motion detect only** below the camera’s action icons. Clear the selected checkbox to stop recording. If motion detection becomes unavailable while motion mode is active, select **Stop motion recording**.

| Mode | When rtc2rec saves video | Default intervals |
| --- | --- | --- |
| **Full record** | Records continuously, even with no viewers. A new clip starts at the first keyframe at or after the target duration. | **File duration** is 10 minutes. |
| **Motion detect only** | Saves buffered video from before the trigger and continues after it. Each new event restarts the **After last motion** timer. | **Before motion** and **After last motion** are 10 seconds each. |
| **Off** | Stops recording. Existing clips remain subject to retention. | None |

The read-only badge updates about once a second. **Saving** means a change is pending. **Off** means recording is disabled. In motion mode, the badge changes from **Waiting** to **Recording** when motion triggers a clip, then returns to **Waiting** when the clip ends. Recording and ONVIF errors appear in the same badge.

### Retention

Under **Config** → **Recording settings**, **Retention (hours)** sets one limit for all cameras. The default is **24\*7** (168 hours, or 7 days). The screenshot above shows **336** hours (14 days).

Enter a number or an expression such as **24\*30**. The field accepts parentheses and previews the result in hours and days. Enter **0** to disable automatic cleanup. Apply the change with **Save defaults**. Changing retention alone does not interrupt recording.

**Shortening retention also affects existing clips at the next hourly cleanup.** rtc2rec deletes completed MP4 clips whose last write is older than the limit, then removes empty hour, day, month and year folders. It skips active recordings and links.

### Archive browser

Select **records**, the second icon on a camera card. The archive opens in a new tab at the latest hour with recordings. Times use the server’s local time.

Choose a **Year**, **Month**, **Day** or **Hour** in the horizontal navigation rows. Each row shows only periods with recordings. Selecting a period opens its latest available hour and updates the previews without reloading the page. Copy the page address to reopen that hour, or use your browser’s Back and Forward buttons to revisit earlier selections.

Previews show the clip start time for continuous recordings and the trigger time for motion recordings. A **Recording** badge marks a clip still being written.

[![Garage archive with Year, Month, Day and Hour rows. The selected hour is 17:00 on 23 December 2026.](website/public/images/rtc2rec-archive.png)](website/public/images/rtc2rec-archive.png)

The archive hides **Year** when only one year has recordings. It hides **Month** when only one month in the selected year has recordings. The full date and hour stay visible above the rows.

[![Compact archive with only Day and Hour rows for December 2026.](website/public/images/rtc2rec-archive-compact.png)](website/public/images/rtc2rec-archive-compact.png)

<a name="built-in-player"></a>

### Built-in player and download

Select a preview to open the player over the archive. The timer at the top left shows elapsed time and total duration. Drag the progress bar to seek. If recording is still in progress, the duration grows as new video becomes available. Use the browser controls to pause, adjust the volume or switch to full screen. Playback requires browser support for the recorded video codec.

Select the **download** icon above the playback controls to save the MP4. For an ongoing recording, the download includes all complete fragments available at the time of the request. Recording continues uninterrupted.

[![Built-in player at 7 seconds of a 21-second clip, with the progress bar, playback controls and MP4 download button](website/public/images/rtc2rec-player.png)](website/public/images/rtc2rec-player.png)

<a name="rtc2rec-and-go2rtc-compared"></a>

## What rtc2rec adds to go2rtc

- Continuous recording with automatic MP4 file rotation.
- Motion-triggered recording via ONVIF with adjustable intervals before the trigger and after the last event.
- Automatic cleanup of completed recordings after the retention period.
- Archive navigation by year, month, day and hour.
- Clip previews with timestamps.
- A built-in archive player with seeking and MP4 downloads.
- Playback while a clip is still being recorded.
- Responsive camera cards with recording controls and status indicators.
- Camera availability checks even when no one is watching.
- A self-hosted web interface with all assets bundled in the recorder.
- A minimal [Docker image](docker/README.md) for direct H.264 and H.265 streams.

## Terms and definitions

- A **stream** is a named video source in go2rtc. Recording requires H.264 or H.265 video.
- A **motion event** is a notification from the camera’s own motion detector. Motion recording requires a camera that supports ONVIF PullPoint subscriptions and reports motion events.
- The **archive** is the folder where rtc2rec stores each stream’s recordings by year, month, day, and hour.

## Architecture

The recorder receives a configured stream and, in motion mode, camera events. It writes MP4 clips to the archive.

The archive browser groups the clips by time and passes the selected clip to the built-in player for playback or download.

```text
Stream + optional motion events
  |
  v
Clip creation (recorder)
  | MP4 clips
  v
Period selection (archive browser)
  | Selected clip
  v
Media delivery (built-in player)
  |
  v
Playback or download
```

### Clip creation

The recorder starts each clip on a video keyframe. In motion mode it keeps recent frames in memory so the file can start before the event. The clip’s timestamp determines its folder and filename in the archive.

### Period selection

The archive browser requests the available periods for one camera. The server checks the selected branch and stops searching each other branch as soon as it finds an accessible clip. The browser requests the clips for the selected hour and loads previews as they come into view.

### Media delivery

The built-in player uses the clip’s path to request video from the server. It automatically selects WebRTC, MSE or HLS for playback. A download request returns the MP4 file directly.
