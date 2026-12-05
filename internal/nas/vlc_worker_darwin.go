package nas

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// RunVLCWorker runs in an isolated child of this executable. The URL is a
// temporary authenticated relay, never the plugin's remote URL or credentials.
func RunVLCWorker(input io.Reader) error {
	var req struct {
		Library, Input, Output string
		Diagnostic             bool
	}
	if err := json.NewDecoder(io.LimitReader(input, 16<<10)).Decode(&req); err != nil {
		return err
	}
	if !filepath.IsAbs(req.Library) || !filepath.IsAbs(req.Output) || !strings.HasPrefix(req.Input, "http://127.0.0.1:") {
		return errors.New("invalid VLC worker input")
	}
	var setenv func(string, string, int32) int32
	if address, e := purego.Dlsym(purego.RTLD_DEFAULT, "setenv"); e == nil {
		purego.RegisterFunc(&setenv, address)
		setenv("VLC_PLUGIN_PATH", filepath.Join(filepath.Dir(req.Library), "../plugins"), 1)
		setenv("VLC_DATA_PATH", filepath.Join(filepath.Dir(req.Library), "../share"), 1)
	}
	h, err := purego.Dlopen(req.Library, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return errors.New("cannot load packaged libVLC")
	}
	defer purego.Dlclose(h)
	var create func(int32, uintptr) uintptr
	var release func(uintptr)
	var mediaNew func(uintptr, string) uintptr
	var option func(uintptr, string)
	var mediaRelease func(uintptr)
	var playerNew func(uintptr) uintptr
	var play func(uintptr) int32
	var state func(uintptr) int32
	var stop, playerRelease func(uintptr)
	for _, e := range []struct {
		fn   any
		name string
	}{{&create, "libvlc_new"}, {&release, "libvlc_release"}, {&mediaNew, "libvlc_media_new_location"}, {&option, "libvlc_media_add_option"}, {&mediaRelease, "libvlc_media_release"}, {&playerNew, "libvlc_media_player_new_from_media"}, {&play, "libvlc_media_player_play"}, {&state, "libvlc_media_player_get_state"}, {&stop, "libvlc_media_player_stop"}, {&playerRelease, "libvlc_media_player_release"}} {
		addr, e2 := purego.Dlsym(h, e.name)
		if e2 != nil {
			return errors.New("incomplete libVLC ABI")
		}
		purego.RegisterFunc(e.fn, addr)
	}
	values := [][]byte{}
	argv := []*byte{}
	options := []string{"--intf=dummy", "--vout=dummy", "--aout=dummy", "--avcodec-hw=none", "--no-video-title-show", "--no-stats"}
	if req.Diagnostic {
		options = append(options, "--verbose=2")
	} else {
		options = append(options, "--quiet")
	}
	for _, arg := range options {
		b := append([]byte(arg), 0)
		values = append(values, b)
		argv = append(argv, &b[0])
	}
	instance := create(int32(len(argv)), uintptr(unsafe.Pointer(&argv[0])))
	runtime.KeepAlive(values)
	runtime.KeepAlive(argv)
	if instance == 0 {
		return errors.New("VLC initialization failed")
	}
	defer release(instance)
	media := mediaNew(instance, req.Input)
	if media == 0 {
		return errors.New("VLC could not open relay")
	}
	defer mediaRelease(media)
	quote := func(s string) string {
		return "'" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "'", "\\'") + "'"
	}
	option(media, ":sout=#transcode{vcodec=h264,venc=x264{preset=veryfast,profile=baseline,keyint=50},vb=1500,acodec=mp4a,ab=160,channels=2,samplerate=48000}:std{access=livehttp{seglen=2,delsegs=false,numsegs=0,index="+quote(filepath.Join(req.Output, "index.m3u8"))+",index-url=segment-########.ts},mux=ts{use-key-frames},dst="+quote(filepath.Join(req.Output, "segment-########.ts"))+"}")
	option(media, ":sout-keep")
	player := playerNew(media)
	if player == 0 {
		return errors.New("VLC player creation failed")
	}
	defer playerRelease(player)
	defer stop(player)
	if play(player) != 0 {
		return errors.New("VLC transcoding could not start")
	}
	deadline := time.NewTimer(2 * time.Hour)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-deadline.C:
			return errors.New("VLC transcoding time limit")
		case <-tick.C:
			switch state(player) {
			case 6:
				return nil
			case 7:
				return errors.New("VLC cannot decode this format")
			}
		}
	}
}
