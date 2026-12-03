package cli

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/LaPingvino/lexington/fdr"
	"github.com/LaPingvino/lexington/fdx"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/rules"
)

// importedFormat reads the format a Final Draft input (.fdr, .fdt,
// .fdx) brings, its element definitions (rules.ImportedFormat), when
// no -e names one: the script is laid out by it, as Final Draft laid it
// out, and -saveformat writes it as a format file to keep (with -formats
// or in an .accolade). With -e the format is the one named, but
// -saveformat still writes the file's.
func importedFormat(o *Options) error {
	if o.Elements != "" && o.SaveFormat == "" {
		return nil
	}
	var read func(io.Reader, string) (rules.Preset, error)
	switch o.From {
	case formatFDR, "fdt":
		read = fdr.ParseFormat
	case internal.FormatFDX:
		read = fdx.ParseFormat
	default:
		if o.SaveFormat != "" {
			return fmt.Errorf("-saveformat: %s brings no format of its own (only Final Draft's .fdr, .fdt and .fdx do)", o.Input)
		}
		return nil
	}
	data := o.in
	if data == nil {
		if o.Input == "" || o.Input == "-" {
			var err error
			if data, err = io.ReadAll(os.Stdin); err != nil {
				return err
			}
			o.in = data
		} else {
			var err error
			if data, err = os.ReadFile(o.Input); err != nil {
				return nil // said when it is read
			}
		}
	}
	p, err := read(bytes.NewReader(data), cmpOr(o.Input, "stdin."+o.From))
	if err != nil {
		return nil // said when it is read
	}
	if o.SaveFormat != "" {
		if err := os.WriteFile(o.SaveFormat, rules.FormatFile(p), 0o644); err != nil {
			return fmt.Errorf("-saveformat: %w", err)
		}
		log.Printf("%s: its format written to %s (-formats %s -e %s uses it)", filepath.Base(o.Input), o.SaveFormat,
			filepath.Dir(o.SaveFormat), trimExt(filepath.Base(o.SaveFormat)))
	}
	if o.Elements != "" {
		return nil
	}
	o.imported = &p
	o.Elements = p.Key
	log.Printf("%s: laid out by its own element settings, as %q (%s); -e %s picks the nearest preset",
		filepath.Base(o.Input), p.Name, p.Key, p.Nearest)
	return nil
}

func trimExt(name string) string { return name[:len(name)-len(filepath.Ext(name))] }
