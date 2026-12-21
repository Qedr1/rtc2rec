# rtc2rec

rtc2rec records camera streams to local MP4 files and plays them back in your browser. Record one camera around the clock and another only when it detects motion.

![Camera list with continuous recording active on cam100 and cam104 waiting for motion](website/public/images/rtc2rec-cameras.png)

rtc2rec is a fork of [go2rtc](https://github.com/AlexxIT/go2rtc). See the original project for [supported cameras and input protocols](https://github.com/AlexxIT/go2rtc#streaming-input), [restreaming options](https://github.com/AlexxIT/go2rtc#streaming-output), <a name="codecs-filters"></a>[codec filters](https://github.com/AlexxIT/go2rtc#codecs-filters), and <a name="two-way-audio"></a>[two-way audio](https://github.com/AlexxIT/go2rtc#two-way-audio).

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

Every hour, rtc2rec deletes expired MP4 clips and removes empty hour, day, month, and year folders. It measures each clip’s age from the last write to the file and skips active recordings and links. **A shorter retention period also applies to existing clips at the next cleanup.**

Choose **Configure** next to a camera, pick a mode, and select **Save camera**.

| Mode | When the recorder saves video | Settings |
| --- | --- | --- |
| **Full record** | Continuously, starting a new file at the next keyframe once the target duration is reached. | **File duration** defaults to 10 minutes. |
| **Motion detect only** | When the camera reports motion. Each new event resets the **After last motion** timer. | **Before motion** and **After last motion** each default to 10 seconds. |
| **Off** | Recording stops. | Global retention still applies to existing clips. |

**Motion detect only** becomes available after rtc2rec successfully subscribes to the camera’s motion events. If discovery fails, enter the camera’s ONVIF address and credentials, save the settings, and select **Probe saved settings**.

You can override the file duration and motion intervals for each camera. Leave a field blank to inherit its default.

![Recording settings showing seven-day retention for all cameras and inherited intervals for cam104](website/public/images/rtc2rec-settings.png)

### Archive browser

In the camera list, select **records** next to a stream. Choose the year, month, day, and hour in the server’s local time. Previews show the start time for continuous clips and the trigger time for motion clips. A **Recording** badge marks a file still being written.

> We intentionally blurred real camera footage in the screenshots below for privacy. The original recordings are unchanged.

![Five blurred previews with timestamps in the same hourly archive folder](website/public/images/rtc2rec-archive.png)

### Built-in player

Select a preview to play the clip. Use the browser controls to pause, adjust the volume, or switch to full screen. Playback requires browser support for the recorded video codec.

Use the download button above the playback controls to save the MP4. For an ongoing recording, the download includes all complete fragments available at the time of the request. Recording continues uninterrupted.

![Built-in player with blurred footage, playback controls, and a download button on the right](website/public/images/rtc2rec-player.png)
