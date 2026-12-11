package main

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"
)

func hex(s string) color.NRGBA {
	v, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

func withA(c color.NRGBA, a float64) color.NRGBA {
	a = math.Max(0, math.Min(1, a))
	c.A = uint8(float64(c.A) * a)
	return c
}

// Interface palette (blues).
var (
	colBg     = hex("#040f1f")
	colBg2    = hex("#0d3a73")
	colNavy   = hex("#0A3D82")
	colNavy2  = hex("#072B5C")
	colAccent = hex("#3D9BFF")
	colFg     = hex("#e3eefc")
	colMute   = hex("#93aecf")
	colInk    = hex("#031225")
	colBack   = hex("#2369c8") // coil, far side
	colNeut   = hex("#5E7F9E") // folder with no stats yet
)

type band struct {
	Key, Label string
	Col        color.NRGBA
	Max        float64
}

type category struct {
	Key, Label string
	Col        color.NRGBA
	Exts       string
}

var categories = []category{
	{"folder", "Folders", hex("#3D8BFD"), ""},
	{"doc", "Documents", hex("#4FC3F7"), "doc docx docm odt ott fodt odm otm sxw stw sxg odf sxm rtf txt md wpd pages dot dotx"},
	{"pdf", "PDF", hex("#EF6F6C"), "pdf xps oxps"},
	{"sheet", "Spreadsheets", hex("#C5E86C"), "xls xlsx xlsm xlsb ods ots fods sxc stc odc otc csv tsv numbers"},
	{"slide", "Presentations", hex("#FFB74D"), "ppt pptx pptm pps ppsx odp otp fodp sxi sti key"},
	{"email", "Email", hex("#4DD0E1"), "msg eml pst ost mbox"},
	{"image", "Images", hex("#CE93D8"), "png jpg jpeg gif bmp tif tiff webp svg heic ico raw odg otg fodg sxd std odi oti"},
	{"media", "Audio / video", hex("#F06292"), "mp3 wav m4a flac ogg aac wma mp4 mov avi mkv wmv webm m4v"},
	{"archive", "Archives", hex("#BCAAA4"), "zip 7z rar tar gz tgz bz2 xz cab iso"},
	{"code", "Code / data", hex("#FFD54F"), "js ts go py ps1 psm1 cs java c cpp h json xml yaml yml html css sql sh bat cmd ipynb odb"},
	{"other", "Other", hex("#B0BEC5"), ""},
}

var (
	catByKey = map[string]category{}
	extToCat = map[string]string{}
)

func init() {
	for _, c := range categories {
		catByKey[c.Key] = c
		for _, x := range strings.Fields(c.Exts) {
			extToCat[x] = c.Key
		}
	}
}

func catOf(e *entry) string {
	if e.Dir {
		return "folder"
	}
	if k, ok := extToCat[e.Ext]; ok {
		return k
	}
	return "other"
}

const (
	kb = 1024.0
	mb = kb * 1024
)

var sizeBands = []band{
	{"s0", "< 100 KB", hex("#3B6FA0"), 100 * kb},
	{"s1", "100 KB – 1 MB", hex("#4FA3D9"), mb},
	{"s2", "1 – 10 MB", hex("#8FD3F0"), 10 * mb},
	{"s3", "10 – 100 MB", hex("#F2C14E"), 100 * mb},
	{"s4", "100 MB +", hex("#F07C4A"), math.Inf(1)},
}

var ageBands = []band{
	{"a0", "≤ 30 days", hex("#3FA9F5"), 30},
	{"a1", "1 – 12 months", hex("#8CC8F0"), 365},
	{"a2", "1 – 3 years", hex("#F2C14E"), 3 * 365},
	{"a3", "3 – 7 years", hex("#F08A4B"), 7 * 365},
	{"a4", "7+ years", hex("#D2564B"), math.Inf(1)},
}

func bandOf(bs []band, v float64) band {
	for _, b := range bs {
		if v <= b.Max {
			return b
		}
	}
	return bs[len(bs)-1]
}

func ageDays(ms int64) float64 { return float64(time.Now().UnixMilli()-ms) / 86400000 }

func iconScale(b int64) float64 {
	if b <= 0 {
		return 0.75
	}
	return math.Max(0.75, math.Min(1.7, 0.75+math.Log10(float64(b))/9*0.95))
}

func fmtN(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func fmtBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	u := []string{"KB", "MB", "GB", "TB", "PB"}
	v, i := float64(b)/1024, 0
	for v >= 1024 && i < len(u)-1 {
		v /= 1024
		i++
	}
	if v >= 10 {
		return fmt.Sprintf("%d %s", int(math.Round(v)), u[i])
	}
	return fmt.Sprintf("%.1f %s", math.Round(v*10)/10, u[i])
}

func plural(n int, u string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s ago", u)
	}
	return fmt.Sprintf("%d %ss ago", n, u)
}

func rel(ms int64) string {
	s := float64(time.Now().UnixMilli()-ms) / 1000
	switch {
	case s < 0:
		return "in the future"
	case s < 60:
		return "just now"
	case s < 3600:
		return plural(int(s/60), "minute")
	case s < 86400:
		return plural(int(s/3600), "hour")
	}
	d := s / 86400
	switch {
	case d < 30:
		return plural(int(d), "day")
	case d < 365:
		return plural(int(d/30), "month")
	}
	return plural(int(d/365), "year")
}

func fmtDate(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).Format("2006-01-02 15:04") + " · " + rel(ms)
}
