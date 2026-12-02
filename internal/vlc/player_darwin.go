package vlc

import (
	"errors"
	"fmt"
	"github.com/ebitengine/purego"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

type api struct {
	newInstance     func(int32, uintptr) uintptr
	releaseInstance func(uintptr)
	newPlayer       func(uintptr) uintptr
	releasePlayer   func(uintptr)
	newLocation     func(uintptr, string) uintptr
	mediaOption     func(uintptr, string)
	setMedia        func(uintptr, uintptr)
	releaseMedia    func(uintptr)
	play            func(uintptr) int32
	pause           func(uintptr, int32)
	stop            func(uintptr)
	state           func(uintptr) int32
	setTime         func(uintptr, int64)
	getTime         func(uintptr) int64
	getLength       func(uintptr) int64
	volume          func(uintptr, int32) int32
	drawable        func(uintptr, uintptr)
	rate            func(uintptr, float32) int32
	audioTracks     func(uintptr) unsafe.Pointer
	subtitleTracks  func(uintptr) unsafe.Pointer
	releaseTracks   func(unsafe.Pointer)
	audioTrack      func(uintptr, int32) int32
	subtitleTrack   func(uintptr, int32) int32
	aspect          func(uintptr, string)
	subtitle        func(uintptr, int32, string, int32) int32
}

var loaded struct {
	sync.Once
	api api
	err error
}

// Only the app's own signed bundle or the explicitly built SDK is loaded.
func load() (*api, error) {
	loaded.Do(func() {
		executable, _ := os.Executable()
		candidates := []string{filepath.Join(filepath.Dir(executable), "../Resources/vlc/lib/libvlc.dylib"), filepath.Join("resources", "darwin-"+runtime.GOARCH, "vlc", "lib", "libvlc.dylib")}
		var handle uintptr
		for _, path := range candidates {
			if _, err := os.Stat(path); err == nil {
				var setenv func(string, string, int32) int32
				if address, err := purego.Dlsym(purego.RTLD_DEFAULT, "setenv"); err == nil {
					purego.RegisterFunc(&setenv, address)
					setenv("VLC_PLUGIN_PATH", filepath.Join(filepath.Dir(path), "../plugins"), 1)
					setenv("VLC_DATA_PATH", filepath.Join(filepath.Dir(path), "../share"), 1)
				}
				handle, loaded.err = purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
				if loaded.err == nil {
					break
				}
			}
		}
		if handle == 0 {
			loaded.err = errors.New("libVLC is missing; install a complete Shanhai build")
			return
		}
		a := &loaded.api
		for _, entry := range []struct {
			target any
			name   string
		}{
			{&a.newInstance, "libvlc_new"}, {&a.releaseInstance, "libvlc_release"}, {&a.newPlayer, "libvlc_media_player_new"}, {&a.releasePlayer, "libvlc_media_player_release"},
			{&a.newLocation, "libvlc_media_new_location"}, {&a.mediaOption, "libvlc_media_add_option"}, {&a.setMedia, "libvlc_media_player_set_media"}, {&a.releaseMedia, "libvlc_media_release"},
			{&a.play, "libvlc_media_player_play"}, {&a.pause, "libvlc_media_player_set_pause"}, {&a.stop, "libvlc_media_player_stop"}, {&a.state, "libvlc_media_player_get_state"},
			{&a.setTime, "libvlc_media_player_set_time"}, {&a.getTime, "libvlc_media_player_get_time"}, {&a.getLength, "libvlc_media_player_get_length"},
			{&a.volume, "libvlc_audio_set_volume"}, {&a.drawable, "libvlc_media_player_set_nsobject"}, {&a.rate, "libvlc_media_player_set_rate"},
			{&a.audioTracks, "libvlc_audio_get_track_description"}, {&a.subtitleTracks, "libvlc_video_get_spu_description"}, {&a.releaseTracks, "libvlc_track_description_list_release"},
			{&a.audioTrack, "libvlc_audio_set_track"}, {&a.subtitleTrack, "libvlc_video_set_spu"}, {&a.aspect, "libvlc_video_set_aspect_ratio"}, {&a.subtitle, "libvlc_media_player_add_slave"},
		} {
			address, err := purego.Dlsym(handle, entry.name)
			if err != nil {
				loaded.err = err
				return
			}
			purego.RegisterFunc(entry.target, address)
		}
	})
	return &loaded.api, loaded.err
}

type player struct {
	api              *api
	instance, handle uintptr
}

func New() (Engine, error) { return newWithOptions(nil) }

func newWithOptions(options []string) (Engine, error) {
	a, err := load()
	if err != nil {
		return nil, err
	}
	var argv []*byte
	var buffers [][]byte
	for _, option := range options {
		value := append([]byte(option), 0)
		buffers = append(buffers, value)
		argv = append(argv, &value[0])
	}
	var args uintptr
	if len(argv) > 0 {
		args = uintptr(unsafe.Pointer(&argv[0]))
	}
	instance := a.newInstance(int32(len(argv)), args)
	runtime.KeepAlive(argv)
	runtime.KeepAlive(buffers)
	if instance == 0 {
		return nil, errors.New("libVLC initialization failed")
	}
	handle := a.newPlayer(instance)
	if handle == 0 {
		a.releaseInstance(instance)
		return nil, errors.New("libVLC player initialization failed")
	}
	return &player{a, instance, handle}, nil
}
func (p *player) Open(url string, headers map[string]string, from time.Duration, hardware bool) error {
	media := p.api.newLocation(p.instance, url)
	if media == 0 {
		return errors.New("libVLC cannot open this media")
	}
	defer p.api.releaseMedia(media)
	p.api.mediaOption(media, ":network-caching=1200")
	p.api.mediaOption(media, fmt.Sprintf(":start-time=%.3f", from.Seconds()))
	hw := "none"
	if hardware {
		hw = "any"
	}
	p.api.mediaOption(media, ":avcodec-hw="+hw)
	for key, value := range headers {
		if strings.ContainsAny(value, "\r\n\x00") {
			return errors.New("invalid media header")
		}
		switch strings.ToLower(key) {
		case "user-agent":
			p.api.mediaOption(media, ":http-user-agent="+value)
		case "referer":
			p.api.mediaOption(media, ":http-referrer="+value)
		case "cookie":
			p.api.mediaOption(media, ":http-cookie="+value)
		default:
			return fmt.Errorf("libVLC does not support the %s header", key)
		}
	}
	p.api.setMedia(p.handle, media)
	return nil
}
func (p *player) Close() {
	if p.handle != 0 {
		p.api.stop(p.handle)
		p.api.releasePlayer(p.handle)
		p.api.releaseInstance(p.instance)
		p.handle = 0
	}
}
func (p *player) Play(on bool) {
	if on {
		p.api.play(p.handle)
	} else {
		p.api.pause(p.handle, 1)
	}
}
func (p *player) Seek(t time.Duration) { p.api.setTime(p.handle, t.Milliseconds()) }
func (p *player) Position() time.Duration {
	return time.Duration(max(0, p.api.getTime(p.handle))) * time.Millisecond
}
func (p *player) Duration() time.Duration {
	return time.Duration(max(0, p.api.getLength(p.handle))) * time.Millisecond
}
func (p *player) State() int32             { return p.api.state(p.handle) }
func (p *player) Volume(v float64)         { p.api.volume(p.handle, int32(min(1, max(0, v))*100)) }
func (p *player) SetDrawable(view uintptr) { p.api.drawable(p.handle, view) }
func (p *player) Rate(rate float32) error {
	if p.api.rate(p.handle, rate) != 0 {
		return errors.New("this media does not support that playback rate")
	}
	return nil
}
func (p *player) SelectTrack(subtitle bool, id int32) {
	if subtitle {
		p.api.subtitleTrack(p.handle, id)
	} else {
		p.api.audioTrack(p.handle, id)
	}
}
func (p *player) SetAspect(ratio string) { p.api.aspect(p.handle, ratio) }
func (p *player) AddSubtitle(url string) error {
	if p.api.subtitle(p.handle, 0, url, 1) != 0 {
		return errors.New("could not load subtitle")
	}
	return nil
}
func (p *player) Tracks(subtitle bool) []Track {
	var head unsafe.Pointer
	if subtitle {
		head = p.api.subtitleTracks(p.handle)
	} else {
		head = p.api.audioTracks(p.handle)
	}
	if head == nil {
		return nil
	}
	defer p.api.releaseTracks(head)
	type description struct {
		id   int32
		_    int32
		name *byte
		next unsafe.Pointer
	}
	var result []Track
	for at := head; at != nil && len(result) < 128; {
		d := *(*description)(at)
		name := ""
		if d.name != nil {
			for i := uintptr(0); i < 4096; i++ {
				b := *(*byte)(unsafe.Add(unsafe.Pointer(d.name), i))
				if b == 0 {
					break
				}
				name += string([]byte{b})
			}
		}
		result = append(result, Track{d.id, name})
		at = d.next
	}
	return result
}
