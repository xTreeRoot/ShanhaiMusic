package nas

import (
	"errors"
	"io"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

const nativeImageAvailable = true

// RunImageWorker accepts only bounded file bytes, not a path/URL or credentials.
// ImageIO runs in a short-lived child so cancellation/crashes cannot kill the
// service. Only a rendered primary image crosses back, not EXIF/XMP/auxiliary data.
func RunImageWorker(input io.Reader, output io.Writer) error {
	raw, err := io.ReadAll(io.LimitReader(input, imageInputLimit+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > imageInputLimit {
		return errors.New("invalid HEIF input size")
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return errors.New("system image decoder unavailable")
	}
	defer purego.Dlclose(cf)
	iio, err := purego.Dlopen("/System/Library/Frameworks/ImageIO.framework/ImageIO", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return errors.New("system image decoder unavailable")
	}
	defer purego.Dlclose(iio)
	var dataCreate func(uintptr, *byte, int64) uintptr
	var dataMutable func(uintptr, int64) uintptr
	var dataLength func(uintptr) int64
	var dataBytes func(uintptr) uintptr
	var stringCreate func(uintptr, string, uint32) uintptr
	var equal func(uintptr, uintptr) bool
	var release func(uintptr)
	var dictionaryCreate func(uintptr, *uintptr, *uintptr, int64, uintptr, uintptr) uintptr
	var dictionaryGet func(uintptr, uintptr) uintptr
	var numberCreate func(uintptr, int64, *int64) uintptr
	var numberGet func(uintptr, int64, *int64) bool
	var sourceCreate func(uintptr, uintptr) uintptr
	var sourceType func(uintptr) uintptr
	var primary func(uintptr) uintptr
	var properties func(uintptr, uintptr, uintptr) uintptr
	var thumbnail func(uintptr, uintptr, uintptr) uintptr
	var destinationCreate func(uintptr, uintptr, uintptr, uintptr) uintptr
	var destinationAdd func(uintptr, uintptr, uintptr)
	var destinationFinalize func(uintptr) bool
	var copyMemory func(unsafe.Pointer, uintptr, uintptr) uintptr
	for _, entry := range []struct {
		lib  uintptr
		fn   any
		name string
	}{
		{cf, &dataCreate, "CFDataCreate"}, {cf, &dataMutable, "CFDataCreateMutable"}, {cf, &dataLength, "CFDataGetLength"}, {cf, &dataBytes, "CFDataGetBytePtr"},
		{cf, &stringCreate, "CFStringCreateWithCString"}, {cf, &equal, "CFEqual"}, {cf, &release, "CFRelease"},
		{cf, &dictionaryCreate, "CFDictionaryCreate"}, {cf, &dictionaryGet, "CFDictionaryGetValue"}, {cf, &numberCreate, "CFNumberCreate"}, {cf, &numberGet, "CFNumberGetValue"},
		{iio, &sourceCreate, "CGImageSourceCreateWithData"}, {iio, &sourceType, "CGImageSourceGetType"}, {iio, &primary, "CGImageSourceGetPrimaryImageIndex"}, {iio, &properties, "CGImageSourceCopyPropertiesAtIndex"}, {iio, &thumbnail, "CGImageSourceCreateThumbnailAtIndex"},
		{iio, &destinationCreate, "CGImageDestinationCreateWithData"}, {iio, &destinationAdd, "CGImageDestinationAddImage"}, {iio, &destinationFinalize, "CGImageDestinationFinalize"},
		{purego.RTLD_DEFAULT, &copyMemory, "memcpy"},
	} {
		address, e := purego.Dlsym(entry.lib, entry.name)
		if e != nil {
			return errors.New("system image decoder ABI unavailable")
		}
		purego.RegisterFunc(entry.fn, address)
	}
	constant := func(lib uintptr, name string) uintptr {
		address, e := purego.Dlsym(lib, name)
		if e != nil {
			return 0
		}
		var value uintptr
		// Dlsym addresses are C memory, not Go pointers. Read through libc's
		// typed memory-copy ABI rather than manufacturing an unsafe Go pointer.
		copyMemory(unsafe.Pointer(&value), address, unsafe.Sizeof(value))
		return value
	}
	keys := []uintptr{constant(iio, "kCGImageSourceCreateThumbnailFromImageAlways"), constant(iio, "kCGImageSourceCreateThumbnailWithTransform"), constant(iio, "kCGImageSourceThumbnailMaxPixelSize")}
	widthKey, heightKey := constant(iio, "kCGImagePropertyPixelWidth"), constant(iio, "kCGImagePropertyPixelHeight")
	truth := constant(cf, "kCFBooleanTrue")
	for _, value := range append(keys, widthKey, heightKey, truth) {
		if value == 0 {
			return errors.New("system image decoder constants unavailable")
		}
	}
	data := dataCreate(0, &raw[0], int64(len(raw)))
	runtime.KeepAlive(raw)
	if data == 0 {
		return errors.New("cannot open image data")
	}
	defer release(data)
	source := sourceCreate(data, 0)
	if source == 0 {
		return errors.New("invalid HEIF image")
	}
	defer release(source)
	accepted := false
	for _, kind := range []string{"public.heic", "public.heif"} {
		value := stringCreate(0, kind, 0x08000100)
		if value != 0 {
			accepted = accepted || equal(sourceType(source), value)
			release(value)
		}
	}
	if !accepted {
		return errors.New("file is not a supported HEIF image")
	}
	index := primary(source)
	props := properties(source, index, 0)
	if props == 0 {
		return errors.New("HEIF image metadata unavailable")
	}
	defer release(props)
	var width, height int64
	w, h := dictionaryGet(props, widthKey), dictionaryGet(props, heightKey)
	if w == 0 || h == 0 || !numberGet(w, 4, &width) || !numberGet(h, 4, &height) || !imageDimensionsAllowed(width, height) {
		return errors.New("HEIF image dimensions exceed limit")
	}
	maxDimension := int64(imagePreviewDimension)
	number := numberCreate(0, 4, &maxDimension)
	if number == 0 {
		return errors.New("cannot configure image preview")
	}
	defer release(number)
	values := []uintptr{truth, truth, number}
	// Null callbacks are valid for this synchronous scope: all values remain
	// owned until after the image/options are released.
	options := dictionaryCreate(0, &keys[0], &values[0], int64(len(keys)), 0, 0)
	runtime.KeepAlive(keys)
	runtime.KeepAlive(values)
	if options == 0 {
		return errors.New("cannot configure image preview")
	}
	defer release(options)
	image := thumbnail(source, index, options)
	if image == 0 {
		return errors.New("HEIF image decoding failed")
	}
	defer release(image)
	pngType := stringCreate(0, "public.png", 0x08000100)
	if pngType == 0 {
		return errors.New("cannot encode image preview")
	}
	defer release(pngType)
	result := dataMutable(0, 0)
	if result == 0 {
		return errors.New("cannot encode image preview")
	}
	defer release(result)
	destination := destinationCreate(result, pngType, 1, 0)
	if destination == 0 {
		return errors.New("cannot encode image preview")
	}
	defer release(destination)
	destinationAdd(destination, image, 0)
	if !destinationFinalize(destination) {
		return errors.New("cannot encode image preview")
	}
	length := dataLength(result)
	if length <= 0 || length > imageOutputLimit {
		return errors.New("image preview output exceeds limit")
	}
	pointer := dataBytes(result)
	if pointer == 0 {
		return errors.New("image preview output unavailable")
	}
	rendered := make([]byte, int(length))
	copyMemory(unsafe.Pointer(&rendered[0]), pointer, uintptr(length))
	_, err = output.Write(rendered)
	return err
}
