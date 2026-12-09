// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package production

import (
	"errors"
	"io/fs"

	"github.com/LaPingvino/lexington/bundle"
)

// Read reads a bundle's breakdown and schedule (Accolade's, in
// assets/production/): empty ones where it has none.
func Read(b *bundle.Bundle) (Breakdown, Schedule, error) {
	read := func(name string) ([]byte, error) {
		data, err := b.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return data, err
	}
	data, err := read(BreakdownName)
	if err != nil {
		return Breakdown{Version: 1}, Schedule{Version: 1}, err
	}
	f, err := ParseBreakdown(data)
	if err != nil {
		return f, Schedule{Version: 1}, err
	}
	if data, err = read(ScheduleName); err != nil {
		return f, Schedule{Version: 1}, err
	}
	s, err := ParseSchedule(data)
	return f, s, err
}
