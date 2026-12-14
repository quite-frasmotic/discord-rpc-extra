package main

// Video previews (EMBED_MODE=video, as fxdrome's "video" mode): Discord plays video in link previews
// but not audio, so a song page's preview is an MP4 of the song's cosmos moving to its music, as the
// page's visualiser does (motion.go), with the song's audio. ffmpeg decodes the song and encodes
// the frames. Each song's video is kept for any later link to it, the least recently used going
// once the videos take more than their space (VIDEO_CACHE_MB).
//
//	/id/<track>/video.mp4?exp=&sig=   the video (waits for it to be made)

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	videoMaxSeconds = 600              // longer songs are cut
	videoMaxBytes   = 100 << 20        // larger videos are not offered (copied audio is then encoded)
	videoBitrate    = "128k"           // of the audio
	videoJobs       = 2                // videos made at once
	videoTimeout    = 5 * time.Minute  // for fetching the song and making the video
	videoRetry      = 30 * time.Second // a failed video is not tried again before this
)

// videoSuffix ends the name of each song's video. It changes when videos look different, so the
// earlier ones are made again: ".mp4" had the still picture, ".cosmos.mp4" moved at 930x550,
// ".cosmos2.mp4" took the galaxy's bass from the low mids too, ".cosmos3.mp4" had the pulsar,
// ".cosmos4.mp4" copied MP3 audio, which Discord does not play.
const videoSuffix = ".cosmos5.mp4"

// name is the file name of a song's video, in the service's colours.
func (v *videoMaker) name(id string) string { return id + "." + v.s.cfg.Theme.videoKey() + videoSuffix }

// defaultVideoCache is how much space videos may take, unless VIDEO_CACHE_MB says otherwise.
const defaultVideoCache = 2 << 30

// defaultVideoWait is how long a bot's page request waits for a video being made, unless
// VIDEO_WAIT_SECONDS says otherwise.
const defaultVideoWait = 4 * time.Second

// videoSize is the video's size: the sky in the video's font, made even for H.264.
func videoSize() (int, int) {
	w, h := videoFont.size()
	return w + w%2, h + h%2
}

// videoMaker makes the videos in dir, at most videoJobs at a time. Requests for a video being made
// share its job.
type videoMaker struct {
	s     *Server
	dir   string
	space int64 // bytes the videos may take
	slots chan struct{}

	cleaning sync.Mutex

	mu   sync.Mutex
	jobs map[string]*videoJob
}

type videoJob struct {
	done chan struct{} // closed once file or err is set
	file string
	err  error
}

func newVideoMaker(s *Server, dir string) *videoMaker {
	space := s.cfg.VideoCache
	if space <= 0 {
		space = defaultVideoCache
	}
	return &videoMaker{s: s, dir: dir, space: space, slots: make(chan struct{}, videoJobs), jobs: map[string]*videoJob{}}
}

// job starts making the video of a song, for the reason why, or joins the job making it.
func (v *videoMaker) job(id, why string) *videoJob {
	v.mu.Lock()
	defer v.mu.Unlock()
	if job, ok := v.jobs[id]; ok {
		return job
	}
	job := &videoJob{done: make(chan struct{})}
	v.jobs[id] = job
	go func() {
		job.file, job.err = v.make(id, why)
		close(job.done)
		forget := func() { v.mu.Lock(); delete(v.jobs, id); v.mu.Unlock() }
		if job.err == nil {
			forget()
			return
		}
		log.Printf("[%s] video: %v", id, job.err)
		time.AfterFunc(videoRetry, forget)
	}()
	return job
}

// start begins making the video of a song, if it is not made or being made, so it is ready by the
// time a link to it is posted: when a link is made (api.go) and when someone opens the song page.
func (v *videoMaker) start(id, why string) {
	v.job(id, why)
}

// ready starts the video and reports whether it is made, waiting up to wait for it. A video still
// being made is not offered: bots give up on a video that takes too long, which leaves the
// preview broken, so it shows the picture instead.
func (v *videoMaker) ready(id string, wait time.Duration) bool {
	job := v.job(id, "preview")
	select {
	case <-job.done:
		return job.err == nil
	case <-time.After(wait):
		return false
	}
}

func (v *videoMaker) make(id, why string) (string, error) {
	file := filepath.Join(v.dir, v.name(id))
	if _, err := os.Stat(file); err == nil {
		now := time.Now()
		os.Chtimes(file, now, now) // used: the cleaner keeps the most recently used
		return file, nil
	}
	log.Printf("[%s] video started by %s", id, why)
	v.slots <- struct{}{}
	defer func() { <-v.slots }()
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), videoTimeout)
	defer cancel()

	work, err := os.MkdirTemp(v.dir, id+"-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	// The song, whole, as ffmpeg cannot read every format from a pipe.
	song := filepath.Join(work, "song")
	if err := v.download(ctx, id, song); err != nil {
		return "", err
	}
	downloaded := time.Now()
	audio := newSongAudio(ctx, song, filepath.Join(work, "audio.m4a"))

	moving := filepath.Join(work, "cosmos.mp4")
	frames, err := v.renderCosmos(ctx, id, song, moving, videoMaxSeconds)
	if err != nil {
		return "", err
	}
	rendered := time.Now()

	out := filepath.Join(work, "video.mp4")
	size, how, err := audio.mux(ctx, moving, out, float64(frames)/videoFPS)
	if err != nil {
		return "", err
	}
	if size > videoMaxBytes {
		return "", fmt.Errorf("%.1f MB, over %d MB", float64(size)/1e6, videoMaxBytes>>20)
	}
	if err := os.Rename(out, file); err != nil {
		return "", err
	}
	v.cleanVideos()
	log.Printf("[%s] video made in %d ms (download %d ms, %d frames in %d ms, mux %d ms), %d KB, audio %s", id,
		time.Since(started).Milliseconds(), downloaded.Sub(started).Milliseconds(), frames,
		rendered.Sub(downloaded).Milliseconds(), time.Since(rendered).Milliseconds(), size/1000, how)
	return file, nil
}

// videoRoom is how much of videoMaxBytes the cosmos is allowed when the song's audio is copied.
const videoRoom = 20 << 20

// songAudio is the audio a video gets: the song's own when players take it in an MP4 and it
// fits, or else AAC. The AAC is encoded while the frames are drawn, so it is ready for muxing.
type songAudio struct {
	song string
	copy bool
	aac  *aacEncoding // nil until needed
}

func newSongAudio(ctx context.Context, song, aac string) *songAudio {
	a := &songAudio{song: song, copy: copyCodecs[probeCodec(ctx, song)] && fileSize(song) <= videoMaxBytes-videoRoom}
	a.aac = &aacEncoding{file: aac, done: make(chan struct{})}
	if !a.copy {
		a.aac.start(ctx, song)
	}
	return a
}

// mux puts the cosmos video and the audio together at out, and returns its size and whether the
// audio was "copied" or made "aac". If copying fails or does not fit, the audio is encoded.
func (a *songAudio) mux(ctx context.Context, video, out string, seconds float64) (int64, string, error) {
	if a.copy {
		if size, err := muxVideo(ctx, video, a.song, out, seconds); err == nil && size <= videoMaxBytes {
			return size, "copied", nil
		}
		a.aac.start(ctx, a.song)
	}
	if err := a.aac.wait(); err != nil {
		return 0, "", err
	}
	size, err := muxVideo(ctx, video, a.aac.file, out, seconds)
	return size, "aac", err
}

// aacEncoding encodes a song's audio as AAC in the background.
type aacEncoding struct {
	file string
	done chan struct{} // closed once err is set
	err  error
}

func (e *aacEncoding) start(ctx context.Context, song string) {
	go func() {
		defer close(e.done)
		cmd := ffmpeg(ctx, "-y", "-i", song, "-map", "0:a:0", "-t", fmt.Sprint(videoMaxSeconds),
			"-c:a", "aac", "-b:a", videoBitrate, "-f", "mp4", e.file)
		e.err = ffmpegError(cmd, cmd.Run())
	}()
}

// wait waits for the encoding and says why it failed.
func (e *aacEncoding) wait() error {
	<-e.done
	return e.err
}

// fileSize is the size of a file, or 0 if it cannot be read.
func fileSize(name string) int64 {
	st, err := os.Stat(name)
	if err != nil {
		return 0
	}
	return st.Size()
}

// copyCodecs are the audio codecs a video keeps as they are: those MP4 holds and browsers (and
// Discord's apps) play from one.
var copyCodecs = map[string]bool{"aac": true, "mp3": true, "flac": true, "opus": true}

// probeCodec names the codec of a file's first audio stream, or "" if ffprobe cannot tell.
func probeCodec(ctx context.Context, file string) string {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=codec_name", "-of", "csv=p=0", file).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// renderCosmos makes a silent video, at out, of the song's cosmos moving to the first length
// seconds of its music, and returns how many frames it has: a little more than the music. One ffmpeg decodes the song for the
// analyser, as mono samples at its rate; another encodes the frames.
func (v *videoMaker) renderCosmos(ctx context.Context, id, song, out string, length int) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // stops the decoder if the encoder fails
	decode := ffmpeg(ctx, "-i", song, "-map", "0:a:0", "-t", fmt.Sprint(length),
		"-ac", "1", "-ar", fmt.Sprint(analyserRate), "-f", "f32le", "pipe:1")
	pcm, err := decode.StdoutPipe()
	if err != nil {
		return 0, err
	}
	w, h := videoSize()
	encode := ffmpeg(ctx, "-y", "-f", "rawvideo", "-pix_fmt", "yuv420p", "-s", fmt.Sprintf("%dx%d", w, h),
		"-framerate", fmt.Sprint(videoFPS), "-i", "pipe:0",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "26", "-pix_fmt", "yuv420p",
		"-f", "mp4", out)
	frames, err := encode.StdinPipe()
	if err != nil {
		return 0, err
	}
	if err := decode.Start(); err != nil {
		return 0, fmt.Errorf("ffmpeg: %v", err)
	}
	if err := encode.Start(); err != nil {
		decode.Wait()
		return 0, fmt.Errorf("ffmpeg: %v", err)
	}

	// The video plays the page from the moment the song starts: the speck, then the big bang while
	// the song begins, and each frame shows the sky from the sound up to its time. When the music
	// ends, the sky stops, the wave runs back in, and the speck stays a moment. Hearing and moving
	// go frame by frame here; the frames are drawn alongside (framePipe).
	s, a, m := newSky(id), newAnalyser(), &motion{}
	pipe := newFramePipe(frames, v.s.palette, s, newBang(id), frameWorkers())
	const dt = 1.0 / videoFPS
	var heard [fftSize]float32 // the latest samples, oldest first
	hop := analyserRate / videoFPS
	chunk := make([]byte, 4*hop)
	in := bufio.NewReaderSize(pcm, 1<<16)
	birth := 0.0
	ok := pipe.add(m.advance(s, a.bins[:], 0), birth)
	for ok {
		n, _ := io.ReadFull(in, chunk)
		if n < 4 {
			break // the song is over (or the decoder failed, which Wait says)
		}
		// A frame's samples outnumber the analyser's, so only the newest fftSize count.
		samples := n / 4
		keep := min(samples, fftSize)
		copy(heard[:], heard[keep:])
		for i := range keep {
			heard[fftSize-keep+i] = math.Float32frombits(binary.LittleEndian.Uint32(chunk[4*(samples-keep+i):]))
		}
		a.hear(&heard)
		birth = grow(birth, true, dt)
		ok = pipe.add(m.advance(s, a.bins[:], dt), birth)
	}
	silence := make([]uint8, fftSize/2) // the page's levels while nothing plays
	for speck := 0; ok && speck < videoFPS/2; {
		if birth = grow(birth, false, dt); birth == 0 {
			speck++
		}
		ok = pipe.add(m.advance(s, silence, 0), birth)
	}
	count, writeErr := pipe.close()
	frames.Close()
	if writeErr != nil {
		cancel() // the encoder failed: stop decoding
	}
	io.Copy(io.Discard, in)
	decodeErr, encodeErr := waitFFmpeg(decode), waitFFmpeg(encode)
	switch {
	case encodeErr != nil:
		return 0, fmt.Errorf("encoding: %w", encodeErr)
	case writeErr != nil:
		return 0, fmt.Errorf("encoding: %w", writeErr)
	case decodeErr != nil:
		return 0, fmt.Errorf("decoding: %w", decodeErr)
	}
	return count, nil
}

// frameWorkers is how many goroutines draw a video's frames: half the CPUs, as x264 wants the
// rest, and at most 4.
func frameWorkers() int {
	return max(1, min(4, runtime.NumCPU()/2))
}

// framePipe draws frames on several goroutines and writes them in order.
type framePipe struct {
	jobs, order chan *frameJob
	free        chan []byte // frames written, to draw again
	workers     sync.WaitGroup
	written     chan struct{} // closed once the writer is done
	failed      atomic.Bool
	count       int   // frames written, for after written
	err         error // why writing failed, for after written
}

type frameJob struct {
	pose  pose
	birth float64
	frame chan []byte // the frame, once drawn
}

func newFramePipe(w io.Writer, palette color.Palette, s sky, b bigBang, workers int) *framePipe {
	p := &framePipe{
		jobs: make(chan *frameJob, 2*workers), order: make(chan *frameJob, 4*workers),
		free: make(chan []byte, 8*workers), written: make(chan struct{}),
	}
	for range workers {
		p.workers.Add(1)
		go func() {
			defer p.workers.Done()
			f := newFrameWriter(palette)
			for j := range p.jobs {
				var frame []byte
				select {
				case frame = <-p.free:
				default:
					frame = make([]byte, frameBytes())
				}
				f.draw(frame, b.universe(j.pose.sky(s), j.birth))
				j.frame <- frame
			}
		}()
	}
	go func() {
		defer close(p.written)
		for j := range p.order {
			frame := <-j.frame
			if p.err == nil {
				if _, p.err = w.Write(frame); p.err != nil {
					p.failed.Store(true)
				} else {
					p.count++
				}
			}
			select {
			case p.free <- frame:
			default:
			}
		}
	}()
	return p
}

// add queues the next frame, and reports false once writing has failed.
func (p *framePipe) add(moment pose, birth float64) bool {
	if p.failed.Load() {
		return false
	}
	j := &frameJob{moment, birth, make(chan []byte, 1)}
	p.order <- j
	p.jobs <- j
	return true
}

// close waits for the frames queued, and returns how many were written and why writing failed.
func (p *framePipe) close() (int, error) {
	close(p.jobs)
	close(p.order)
	<-p.written
	p.workers.Wait()
	return p.count, p.err
}

// muxVideo puts the cosmos video and audio together at out, both copied, as long as the video,
// and returns its size.
func muxVideo(ctx context.Context, video, audio, out string, seconds float64) (int64, error) {
	cmd := ffmpeg(ctx, "-y", "-i", video, "-i", audio, "-map", "0:v:0", "-map", "1:a:0", "-c", "copy",
		"-t", strconv.FormatFloat(seconds, 'f', 2, 64), "-movflags", "+faststart", "-f", "mp4", out)
	if err := ffmpegError(cmd, cmd.Run()); err != nil {
		return 0, err
	}
	return fileSize(out), nil
}

// ffmpeg prepares an ffmpeg command that logs only errors, which ffmpegError reports.
func ffmpeg(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-nostdin", "-hide_banner", "-loglevel", "error"}, args...)...)
	cmd.Stderr = &strings.Builder{}
	return cmd
}

// waitFFmpeg waits for an ffmpeg command to end.
func waitFFmpeg(cmd *exec.Cmd) error {
	return ffmpegError(cmd, cmd.Wait())
}

// ffmpegError describes how an ffmpeg command failed, with the end of its log.
func ffmpegError(cmd *exec.Cmd, err error) error {
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(cmd.Stderr.(*strings.Builder).String())
	if len(msg) > 1000 {
		msg = msg[len(msg)-1000:]
	}
	return fmt.Errorf("ffmpeg: %v: %s", err, msg)
}

// download saves the song's original file.
func (v *videoMaker) download(ctx context.Context, id, to string) error {
	res, err := v.s.navidrome.open(ctx, "stream", url.Values{"id": {id}, "format": {"raw"}}, "")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	ct := res.Header.Get("Content-Type")
	if res.StatusCode != http.StatusOK || strings.HasPrefix(ct, "application/json") || strings.Contains(ct, "xml") {
		return fmt.Errorf("stream: HTTP %d %s", res.StatusCode, ct)
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, res.Body)
	return errors.Join(err, f.Close())
}

// serveVideo sends the video of a song, once it is made.
func (s *Server) serveVideo(w http.ResponseWriter, r *http.Request, id string) {
	if s.cfg.EmbedMode != "video" {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	job := s.videos.job(id, "video request")
	select {
	case <-job.done:
	case <-r.Context().Done():
		return
	}
	if job.err != nil {
		text(w, http.StatusServiceUnavailable, "No video")
		return
	}
	f, err := os.Open(job.file)
	if err != nil {
		text(w, http.StatusServiceUnavailable, "No video")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4") // before ServeContent, which would sniff one
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, "", time.Time{}, f)
}

// cleanVideos deletes the least recently used videos while they take more than their space,
// videos that look as they used to, and leftovers of videos being made.
func (v *videoMaker) cleanVideos() {
	v.cleaning.Lock()
	defer v.cleaning.Unlock()
	entries, err := os.ReadDir(v.dir)
	if err != nil {
		log.Printf("[video] %v", err)
		return
	}
	var videos []os.FileInfo
	for _, e := range entries {
		info, err := e.Info()
		switch {
		case err != nil:
		case e.IsDir(): // being made, or left over
			if time.Since(info.ModTime()) > videoTimeout {
				os.RemoveAll(filepath.Join(v.dir, e.Name()))
			}
		case strings.HasSuffix(e.Name(), videoSuffix):
			videos = append(videos, info)
		case strings.HasSuffix(e.Name(), ".mp4"):
			os.Remove(filepath.Join(v.dir, e.Name()))
		}
	}
	slices.SortFunc(videos, func(a, b os.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
	var used int64
	for _, info := range videos {
		if used += info.Size(); used > v.space {
			os.Remove(filepath.Join(v.dir, info.Name()))
		}
	}
}

// videoWait is how long a bot's page request waits for a video being made.
func (s *Server) videoWait() time.Duration {
	if s.cfg.VideoWait > 0 {
		return s.cfg.VideoWait
	}
	return defaultVideoWait
}
