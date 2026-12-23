import {VideoRTC} from './video-rtc.js';

/**
 * This is example, how you can extend VideoRTC player for your app.
 * Also you can check this example: https://github.com/AlexxIT/WebRTC
 */
class VideoStream extends VideoRTC {
    set divMode(value) {
        this.protocol = value;
        this.video.classList.toggle('mse', value === 'MSE' && !this.timeline);
        this.querySelector('.mode').innerText = value;
        this.querySelector('.status').innerText = '';
    }

    set divError(value) {
        const state = this.querySelector('.mode').innerText;
        if (state !== 'loading') return;
        this.querySelector('.mode').innerText = 'error';
        this.querySelector('.status').innerText = value;
    }

    /**
     * Custom GUI
     */
    oninit() {
        console.debug('stream.oninit');
        super.oninit();

        this.innerHTML = `
        <style>
        video-stream {
            position: relative;
        }
        /*noinspection CssInvalidPseudoSelector*/
        video-stream video.mse::-webkit-media-controls-timeline {
            display: none;
        }
        .info {
            position: absolute;
            top: 0;
            left: 0;
            right: 0;
            padding: 12px;
            color: white;
            display: flex;
            justify-content: space-between;
            pointer-events: none;
        }
        </style>
        <div class="info">
            <div class="status"></div>
            <div class="mode"></div>
        </div>
        `;

        const info = this.querySelector('.info');
        this.insertBefore(this.video, info);
    }

    // Attach only to the archive dialog, never to the live grid or preview probes.
    enableTimeline(label, slider) {
        const video = this.video;
        const clock = seconds => {
            const two = n => String(Math.floor(n)).padStart(2, '0');
            return two(seconds / 60) + ':' + two(seconds % 60);
        };
        let duration = 0, position = 0, id = 0, dragging = false;
        const rtc = () => this.pcState === WebSocket.OPEN;
        // Some native HLS players treat an EVENT playlist as a finite snapshot.
        let growing = false, reload = null, refreshed = 0;
        const staleHLS = () => this.protocol === 'HLS' && Number.isFinite(video.duration) &&
            duration > video.duration + (growing ? 1 : 0.05);
        const refreshHLS = (time, play) => {
            refreshed = duration;
            reload = {time, play};
            video.load();
        };
        video.addEventListener('loadedmetadata', () => {
            if (!reload) return;
            const {time, play} = reload;
            reload = null;
            video.currentTime = Math.min(time, video.duration);
            if (play) this.play();
        });

        const followHLS = () => {
            if (video.ended && duration > refreshed && staleHLS()) refreshHLS(video.currentTime, true);
        };
        video.addEventListener('ended', followHLS);
        const render = () => {
            if (!duration) return;
            const current = Math.min(duration, rtc() ? position : video.currentTime);
            label.hidden = false;
            label.textContent = clock(dragging ? slider.valueAsNumber : current) + ' / ' + clock(duration);
            // MediaStream and unbounded HLS have no native file timeline.
            slider.hidden = !rtc() && !(this.protocol === 'HLS' && (growing || !Number.isFinite(video.duration) || staleHLS()));
            if (!dragging) slider.value = current;
        };
        const seek = time => {
            if (!duration || this.wsState !== WebSocket.OPEN) return;
            const mode = rtc() ? 'rtc' : 'mse';
            this.querySelector('.status').textContent = '';
            this.send({type:'seek', value:{mode, id:++id, time:Math.min(time, duration), paused:video.paused}});
        };
        slider.oninput = () => {
            dragging = true;
            render();
        };
        slider.onchange = () => {
            dragging = false;
            if (rtc()) {
                position = slider.valueAsNumber;
                seek(position);
            } else if (reload) {
                // load() temporarily pauses the element. Keep the pending play state.
                reload.time = slider.valueAsNumber;
            } else if (staleHLS() && slider.valueAsNumber >= video.duration) {
                refreshHLS(slider.valueAsNumber, !video.paused || video.ended);
            } else {
                const resume = growing && video.ended;
                video.currentTime = slider.valueAsNumber;
                if (resume) this.play();
            }
        };
        video.addEventListener('timeupdate', render);
        video.addEventListener('durationchange', render);
        video.addEventListener('seeking', () => {
            if (rtc() || this.protocol !== 'MSE') return;
            const ranges = video.buffered;
            // A disjoint range can run out before the current server cursor.
            if (ranges.length !== 1 || video.currentTime < ranges.start(0) || video.currentTime >= ranges.end(0)) {
                seek(video.currentTime);
            }
        });
        for (const event of ['pause', 'play']) video.addEventListener(event, () => {
            if (rtc() && (event === 'pause' || id)) seek(position);
        });
        this.timeline = msg => {
            if (!msg) {
                duration = position = id = refreshed = 0;
                dragging = growing = false;
                reload = null;
                label.hidden = slider.hidden = true;
            } else if (msg.type === 'timeline') {
                duration = msg.value.duration;
                growing = msg.value.growing;
                slider.max = duration;
                followHLS();
            } else if (msg.type === 'error' && /^(timeline|seek):/.test(msg.value)) {
                this.querySelector('.status').textContent = msg.value;
                return;
            } else if (msg.type === 'position' && msg.value.id === id) {
                position = msg.value.time;
            } else if (msg.type === 'ended' && msg.value === 'rtc' && rtc()) {
                position = duration;
            } else return;
            render();
        };
    }

    onconnect() {
        console.debug('stream.onconnect');
        const result = super.onconnect();
        if (result) this.divMode = 'loading';
        return result;
    }

    ondisconnect() {
        console.debug('stream.ondisconnect');
        super.ondisconnect();
        if (this.timeline) this.timeline();
    }

    onopen() {
        console.debug('stream.onopen');
        const result = super.onopen();

        if (this.playback && result.includes('hls')) this.divMode = 'HLS';
        if (this.timeline) {
            this.onmessage.timeline = this.timeline;
            this.send({type:'timeline'});
        }
        this.onmessage['stream'] = msg => {
            console.debug('stream.onmessge', msg);
            switch (msg.type) {
                case 'ended':
                    if (this.playback && msg.value === 'rtc' && this.pcState === WebSocket.OPEN) {
                        this.querySelector('.status').textContent = 'Ended';
                    }
                    break;
                case 'error':
                    this.divError = msg.value;
                    break;
                case 'mse':
                case 'hls':
                case 'mp4':
                case 'mjpeg':
                    this.divMode = msg.type.toUpperCase();
                    break;
            }
        };

        return result;
    }

    onclose() {
        console.debug('stream.onclose');
        return super.onclose();
    }

    onpcvideo(ev) {
        console.debug('stream.onpcvideo');
        super.onpcvideo(ev);

        if (this.pcState !== WebSocket.CLOSED) {
            this.divMode = 'RTC';
        }
    }
}

customElements.define('video-stream', VideoStream);
