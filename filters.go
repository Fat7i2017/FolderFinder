package main

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
)

type Filters struct {
	Type       string
	Extensions []string
	From, To   int64
}

func (f Filters) active() bool {
	return f.Type != "" || len(f.Extensions) > 0 || f.From != 0 || f.To != 0
}
func parseFilters(kind, extensions, from, to string) (Filters, error) {
	f := Filters{Type: kind}
	if kind != "" {
		if _, ok := fileTypes[kind]; !ok {
			return f, errors.New("Unknown file type")
		}
	}
	for _, e := range strings.FieldsFunc(strings.ToLower(extensions), func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		e = strings.TrimPrefix(e, "*.")
		e = strings.TrimPrefix(e, ".")
		if e != "" {
			f.Extensions = append(f.Extensions, "."+e)
		}
	}
	if from != "" {
		d, e := time.ParseInLocation("2006-01-02", from, time.Local)
		if e != nil {
			return f, errors.New("Invalid start date")
		}
		f.From = d.Unix()
	}
	if to != "" {
		d, e := time.ParseInLocation("2006-01-02", to, time.Local)
		if e != nil {
			return f, errors.New("Invalid end date")
		}
		f.To = d.AddDate(0, 0, 1).Unix()
	}
	if f.From != 0 && f.To != 0 && f.From >= f.To {
		return f, errors.New("Start date must be on or before end date")
	}
	return f, nil
}

var fileTypes = map[string]string{
	"images":        ".jpg .jpeg .png .gif .webp .heic .heif .tif .tiff .bmp .svg .avif .raw .cr2 .nef",
	"pdf":           ".pdf",
	"design":        ".ai .psd .psb .indd .idml .eps .aep .prproj .afdesign .afphoto .fig .sketch",
	"documents":     ".doc .docx .odt .rtf .txt .md .pages",
	"spreadsheets":  ".xls .xlsx .xlsm .csv .tsv .ods .numbers",
	"presentations": ".ppt .pptx .odp .key",
	"video":         ".mp4 .mov .avi .mkv .webm .m4v .wmv .mpeg .mpg",
	"audio":         ".mp3 .wav .m4a .aac .ogg .flac .aiff",
	"archives":      ".zip .rar .7z .tar .gz .bz2 .xz",
}

func (f Filters) matches(e Entry) bool {
	ext := strings.ToLower(filepath.Ext(e.Name))
	if f.Type != "" {
		if e.Folder || !strings.Contains(" "+fileTypes[f.Type]+" ", " "+ext+" ") || ext == "" {
			return false
		}
	}
	if len(f.Extensions) > 0 {
		if e.Folder {
			return false
		}
		ok := false
		for _, x := range f.Extensions {
			if x == ext {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if f.From != 0 || f.To != 0 {
		if !e.HasModified {
			return false
		}
		if f.From != 0 && e.Modified < f.From {
			return false
		}
		if f.To != 0 && e.Modified >= f.To {
			return false
		}
	}
	return true
}
