package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/shqingda/versta/view"
)

// systemFonts reads the font families, a few at a time: AppKit has them on
// the main thread, and all at once would hold it for a moment.
func systemFonts() []view.FontRow {
	const fixedPitch = 1 << 10 // NSFixedPitchFontMask
	var rows []view.FontRow
	manager := func() objc.ID { return class("NSFontManager").Send(sel("sharedFontManager")) }
	each := func(list objc.ID, fn func(objc.ID)) {
		for i := range objc.Send[uint](list, sel("count")) {
			fn(list.Send(sel("objectAtIndex:"), i))
		}
	}
	mygo.RunOnMain(func() {
		each(manager().Send(sel("availableFontFamilies")), func(f objc.ID) {
			if name := goString(f); !strings.HasPrefix(name, ".") {
				rows = append(rows, view.FontRow{ID: name})
			}
		})
	})
	for part := range slices.Chunk(rows, 20) {
		mygo.RunOnMain(func() {
			for i := range part {
				r := &part[i]
				family := nsString(r.ID)
				r.Name = cmp.Or(goString(manager().Send(sel("localizedNameForFamily:face:"), family, uintptr(0))), r.ID)
				each(manager().Send(sel("availableMembersOfFontFamily:"), family), func(m objc.ID) {
					traits := objc.Send[uint](m.Send(sel("objectAtIndex:"), uint(3)), sel("unsignedIntegerValue"))
					r.Fixed = r.Fixed || traits&fixedPitch != 0
				})
			}
		})
	}
	slices.SortStableFunc(rows, func(a, b view.FontRow) int {
		if a.Fixed != b.Fixed {
			if a.Fixed {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return rows
}
