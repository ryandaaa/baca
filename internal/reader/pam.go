package reader

import (
	"bufio"
	"errors"
	"image"
	"image/draw"
	"io"
	"os"
	"strconv"
	"strings"
)

const pamHeaderLimit = 4096

func readPAMFile(path string) (*image.RGBA, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > MaxEntry {
		return nil, errors.New("PAM exceeds file limit")
	}
	return decodePAM(f, st.Size())
}

// decodePAM accepts the pinned engine's P7 RGB/RGB_ALPHA, 8-bit format.
// Header/pixel limits and exact file length are checked before allocating.
func decodePAM(input io.Reader, size int64) (*image.RGBA, error) {
	r := bufio.NewReaderSize(input, pamHeaderLimit)
	headerBytes := 0
	line, e := r.ReadSlice('\n')
	if e != nil || strings.TrimSpace(string(line)) != "P7" {
		return nil, errors.New("Invalid PAM header")
	}
	headerBytes += len(line)
	fields := map[string]string{}
	for {
		line, e = r.ReadSlice('\n')
		if e != nil {
			return nil, errors.New("Invalid PAM header")
		}
		headerBytes += len(line)
		if headerBytes > pamHeaderLimit {
			return nil, errors.New("PAM header too long")
		}
		s := strings.TrimSpace(string(line))
		if s == "ENDHDR" {
			break
		}
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		parts := strings.Fields(s)
		if len(parts) != 2 {
			return nil, errors.New("Invalid PAM field")
		}
		switch parts[0] {
		case "WIDTH", "HEIGHT", "DEPTH", "MAXVAL", "TUPLTYPE":
		default:
			return nil, errors.New("Unsupported PAM field")
		}
		if _, exists := fields[parts[0]]; exists {
			return nil, errors.New("Duplicate PAM field")
		}
		fields[parts[0]] = parts[1]
	}
	w, e1 := strconv.ParseInt(fields["WIDTH"], 10, 64)
	h, e2 := strconv.ParseInt(fields["HEIGHT"], 10, 64)
	depth, e3 := strconv.Atoi(fields["DEPTH"])
	tuple := fields["TUPLTYPE"]
	if e1 != nil || e2 != nil || e3 != nil || w < 1 || h < 1 || w > maxPixels || h > maxPixels || w*h > maxPixels || fields["MAXVAL"] != "255" ||
		!(depth == 3 && tuple == "RGB" || depth == 4 && tuple == "RGB_ALPHA") {
		return nil, errors.New("Unsupported PAM geometry or pixel format")
	}
	payload := w * h * int64(depth)
	if payload > MaxEntry || size != int64(headerBytes)+payload || size > MaxEntry {
		return nil, errors.New("PAM length exceeds bounds")
	}
	im := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	if depth == 4 {
		if _, e = io.ReadFull(r, im.Pix); e != nil {
			return nil, e
		}
		// The engine writes straight RGB_ALPHA. Opaque PDF pages can use
		// their bytes directly. For transparent input use Go's exact
		// NRGBA-to-premultiplied conversion (same as the PNG path).
		opaque := true
		for i := 3; i < len(im.Pix); i += 4 {
			if im.Pix[i] != 255 {
				opaque = false
				break
			}
		}
		if !opaque {
			n := &image.NRGBA{Pix: im.Pix, Stride: im.Stride, Rect: im.Rect}
			converted := image.NewRGBA(im.Rect)
			draw.Draw(converted, converted.Bounds(), n, n.Bounds().Min, draw.Src)
			im = converted
		}
	} else {
		row := make([]byte, int(w)*3)
		for y := 0; y < int(h); y++ {
			if _, e = io.ReadFull(r, row); e != nil {
				return nil, e
			}
			dst := im.Pix[y*im.Stride:]
			for x := 0; x < int(w); x++ {
				copy(dst[x*4:x*4+3], row[x*3:x*3+3])
				dst[x*4+3] = 255
			}
		}
	}
	return im, nil
}
