package main

// Video previews (EMBED_MODE=video, as fxdrome's "video" mode): Discord plays video in link previews
// but not audio, so a song page's preview is an MP4 of the song's cosmos picture (preview.go) with
// the song's audio, made by ffmpeg and kept for as long as links work.
//
//	/id/<track>/video.mp4?exp=&sig=   the video (waits for it to be made)

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	videoMaxSeconds = 600              // longer songs are cut
	videoMaxBytes   = 50 << 20         // larger videos are not offered (copied audio is then encoded)
	videoBitrate    = "128k"           // of the audio
	videoJobs       = 2                // videos made at once
	videoWait       = 4 * time.Second  // how long a bot's page request waits for its video
	videoTimeout    = 3 * time.Minute  // for fetching the song and running ffmpeg
	videoRetry      = 30 * time.Second // a failed video is not tried again before this
)

// videoSize is the video's size: the picture's, made even for H.264.
func videoSize() (int, int) {
	w, h := previewSize(false)
	return w + w%2, h + h%2
}

// videoMaker makes the videos in dir, at most videoJobs at a time. Requests for a video being made
// share its job.
type videoMaker struct {
	s     *Server
	dir   string
	slots chan struct{}

	mu   sync.Mutex
	jobs map[string]*videoJob
}

type videoJob struct {
	done chan struct{} // closed once file or err is set
	file string
	err  error
}

func newVideoMaker(s *Server, dir string) *videoMaker {
	return &videoMaker{s: s, dir: dir, slots: make(chan struct{}, videoJobs), jobs: map[string]*videoJob{}}
}

// job starts making the video of a song, or joins the job making it.
func (v *videoMaker) job(id string) *videoJob {
	v.mu.Lock()
	defer v.mu.Unlock()
	if job, ok := v.jobs[id]; ok {
		return job
	}
	job := &videoJob{done: make(chan struct{})}
	v.jobs[id] = job
	go func() {
		job.file, job.err = v.make(id)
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

// ready starts the video and reports whether it can be offered: made, or still being made after
// wait (the bot's request for it then waits). A video that failed is not offered.
func (v *videoMaker) ready(id string, wait time.Duration) bool {
	job := v.job(id)
	select {
	case <-job.done:
		return job.err == nil
	case <-time.After(wait):
		return true
	}
}

func (v *videoMaker) make(id string) (string, error) {
	file := filepath.Join(v.dir, id+".mp4")
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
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
	var picture bytes.Buffer
	if err := png.Encode(&picture, drawPreview(id, false)); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(work, "cosmos.png"), picture.Bytes(), 0o600); err != nil {
		return "", err
	}

	// -shortest lets the picture run on a few seconds past the audio, so the song's length also
	// ends the video, when Navidrome knows it.
	length := videoMaxSeconds
	if info, err := v.s.lookupSong(ctx, id); err == nil && info.Duration > 0 {
		length = min(length, info.Duration+1)
	}
	out := filepath.Join(work, "video.mp4")
	// The song's audio as it is, when players take it in an MP4 and it fits: encoding it takes most
	// of the time. Otherwise (or if copying fails) it is made AAC.
	audio := "aac"
	var size int64
	if copyCodecs[probeCodec(ctx, song)] {
		if size, err = encodeVideo(ctx, work, song, out, length, true); err == nil && size <= videoMaxBytes {
			audio = "copied"
		}
	}
	if audio == "aac" {
		if size, err = encodeVideo(ctx, work, song, out, length, false); err != nil {
			return "", err
		}
	}
	if size > videoMaxBytes {
		return "", fmt.Errorf("%.1f MB, over %d MB", float64(size)/1e6, videoMaxBytes>>20)
	}
	if err := os.Rename(out, file); err != nil {
		return "", err
	}
	log.Printf("[%s] video made in %d ms, %d KB, audio %s", id, time.Since(started).Milliseconds(), size/1000, audio)
	return file, nil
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

// encodeVideo makes out from the picture in work and the song's audio, copied or encoded as AAC,
// and returns its size.
func encodeVideo(ctx context.Context, work, song, out string, length int, copyAudio bool) (int64, error) {
	audio := []string{"-c:a", "aac", "-b:a", videoBitrate}
	if copyAudio {
		audio = []string{"-c:a", "copy"}
	}
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-loop", "1", "-framerate", "5", "-i", filepath.Join(work, "cosmos.png"),
		"-i", song,
		"-map", "0:v:0", "-map", "1:a:0",
		"-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2:color=0x0b0e13,format=yuv420p",
		"-c:v", "libx264", "-tune", "stillimage", "-preset", "veryfast", "-r", "5"}
	args = append(args, audio...)
	args = append(args, "-shortest", "-t", fmt.Sprint(length), "-movflags", "+faststart", "-f", "mp4", out)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 1000 {
			msg = msg[len(msg)-1000:]
		}
		return 0, fmt.Errorf("ffmpeg: %v: %s", err, msg)
	}
	st, err := os.Stat(out)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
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
	job := s.videos.job(id)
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

// cleanVideos deletes videos older than links last, and leftovers of videos being made.
func (v *videoMaker) cleanVideos() {
	entries, err := os.ReadDir(v.dir)
	if err != nil {
		log.Printf("[video] %v", err)
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > linkTTL+videoTimeout {
			os.RemoveAll(filepath.Join(v.dir, e.Name()))
		}
	}
}
