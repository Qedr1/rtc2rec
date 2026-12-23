# rtc2rec

rtc2rec records camera streams to local MP4 files and plays them back in your browser. Record one camera around the clock and another only when it detects motion.

rtc2rec is a fork of [go2rtc](https://github.com/AlexxIT/go2rtc). See the original project for [supported cameras and input protocols](https://github.com/AlexxIT/go2rtc#streaming-input), [restreaming options](https://github.com/AlexxIT/go2rtc#streaming-output), <a name="codecs-filters"></a>[codec filters](https://github.com/AlexxIT/go2rtc#codecs-filters), and <a name="two-way-audio"></a>[two-way audio](https://github.com/AlexxIT/go2rtc#two-way-audio).

## Home page

[![Desktop and mobile home pages side by side. Camera 01 is online and waiting for motion.](website/public/images/rtc2rec-cameras.png)](website/public/images/rtc2rec-cameras.png)

On mobile, recording controls sit below the camera actions. Select a screenshot to enlarge it.

The screenshots show one camera under a sample name, with extra space for labels. Private settings are hidden and camera footage is blurred.

### Live video and camera status

Select a camera name in **Cams** to watch it live. To watch several cameras together, check their boxes or use the checkbox in the **Cams** header to select all. Choose which playback modes to allow (WebRTC, MSE, HLS or MJPEG), then select **stream** above the list. Selecting cameras for viewing leaves recording unchanged.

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

In **Record**, select **Full record** or **Motion detect only** for a camera. Clear the selected mode to stop recording. If motion detection becomes unavailable while motion mode is enabled, use **Stop motion recording**.

The **recording status** badge updates automatically about once a second. In motion mode, **Waiting** changes to **Recording** when motion triggers a clip and returns to **Waiting** when the clip ends. **Off** means recording is disabled. The badge also shows **Saving** while a change is pending and reports recording or ONVIF errors.

Select the status badge to open that camera’s [recording settings](#recorder).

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

Open **record** at **/record.html** and set **Archive root** to an absolute path the service can write to.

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

[![Archive path and three blurred motion clips with trigger times and playback buttons](website/public/images/rtc2rec-archive.png)](website/public/images/rtc2rec-archive.png)

### Built-in player

Select a preview to play the clip. The **progress bar** tracks playback, and the timer in the upper left shows elapsed time and total duration. Drag the slider to jump to another point in the recording. For a clip still being recorded, the duration grows as new video becomes available.

Use the browser controls to pause, adjust the volume, or switch to full screen. Playback requires browser support for the recorded video codec.

Use the download button above the playback controls to save the MP4. For an ongoing recording, the download includes all complete fragments available at the time of the request. Recording continues uninterrupted.

[![Built-in player at 7 seconds of a 20-second clip, with the progress bar, playback controls and MP4 download button](website/public/images/rtc2rec-player.png)](website/public/images/rtc2rec-player.png)
