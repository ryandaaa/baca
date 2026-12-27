package app

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/ryandaaa/baca/internal/reader"
)

const annotationStorageLimit = 12 << 20

type annotationSizeCache struct {
	valid   bool
	epoch   uint64
	total   int
	entries map[string]int
}

// Measure the compact encoding once, then account for only the changed
// document entry. Map keys and values use the same JSON escaping as the
// actual state writer. This preserves the exact storage limit without
// marshalling thousands of unrelated marks on each selection.
func (a *App) annotationMapSize() (int, error) {
	c := &a.annotationSizes
	if c.valid && c.epoch == a.annotationEpoch {
		return c.total, nil
	}
	if a.Annotations == nil {
		*c = annotationSizeCache{valid: true, epoch: a.annotationEpoch, total: 2, entries: map[string]int{}}
		return 2, nil
	}
	raw, e := json.Marshal(a.Annotations)
	if e != nil {
		return 0, e
	}
	*c = annotationSizeCache{valid: true, epoch: a.annotationEpoch, total: len(raw), entries: map[string]int{}}
	return c.total, nil
}

func annotationEntrySize(path string, marks []reader.Annotation) (int, error) {
	key, e := json.Marshal(path)
	if e != nil {
		return 0, e
	}
	value, e := json.Marshal(marks)
	if e != nil {
		return 0, e
	}
	return len(key) + 1 + len(value), nil
}

func (a *App) annotationEntryBytes(path string) (int, error) {
	if _, e := a.annotationMapSize(); e != nil {
		return 0, e
	}
	if n, ok := a.annotationSizes.entries[path]; ok {
		return n, nil
	}
	old, exists := a.Annotations[path]
	if !exists {
		return 0, nil
	}
	n, e := annotationEntrySize(path, old)
	if e == nil {
		a.annotationSizes.entries[path] = n
	}
	return n, e
}

func (a *App) appendAnnotation(path string, m reader.Annotation) error {
	old := a.Annotations[path]
	marks := make([]reader.Annotation, len(old)+1)
	copy(marks, old)
	marks[len(old)] = m
	var n int
	var e error
	if len(old) > 0 {
		n, e = a.annotationEntryBytes(path)
		if e != nil {
			return e
		}
		raw, e := json.Marshal(m)
		if e != nil {
			return e
		}
		n += len(raw) + 1 // one new array member and separating comma
	} else {
		n, e = annotationEntrySize(path, marks)
		if e != nil {
			return e
		}
	}
	return a.installAnnotations(path, marks, n, true)
}

func (a *App) deleteAnnotation(path string, id int64) error {
	old := a.Annotations[path]
	marks := slices.DeleteFunc(slices.Clone(old), func(x reader.Annotation) bool { return x.ID == id })
	if len(marks) == len(old) {
		return nil
	}
	n := 0
	if len(marks) > 0 {
		var e error
		n, e = a.annotationEntryBytes(path)
		if e != nil {
			return e
		}
		for _, m := range old {
			if m.ID != id {
				continue
			}
			raw, e := json.Marshal(m)
			if e != nil {
				return e
			}
			n -= len(raw) + 1 // array remains nonempty, so one comma disappears
		}
	}
	return a.installAnnotations(path, marks, n, false)
}

// Marks are immutable after publication. Every mutation replaces the
// document slice and the map, so state snapshots, paint caches and the
// exporter can share the previous version safely.
func (a *App) installAnnotations(path string, marks []reader.Annotation, newEntry int, enforceLimit bool) error {
	total, e := a.annotationMapSize()
	if e != nil {
		return e
	}
	c := &a.annotationSizes
	count := len(a.Annotations)
	if _, exists := a.Annotations[path]; exists {
		entry, e := a.annotationEntryBytes(path)
		if e != nil {
			return e
		}
		total -= entry
		count--
		if count > 0 {
			total--
		} // separating comma
	}
	if len(marks) > 0 {
		total += newEntry
		if count > 0 {
			total++
		}
	}
	if enforceLimit && total > annotationStorageLimit {
		return errors.New("Annotation storage limit reached")
	}
	next := maps.Clone(a.Annotations)
	if next == nil {
		next = map[string][]reader.Annotation{}
	}
	if len(marks) == 0 {
		delete(next, path)
		delete(c.entries, path)
	} else {
		next[path] = marks
		c.entries[path] = newEntry
	}
	a.Annotations = next
	a.annotationEpoch++
	c.epoch = a.annotationEpoch
	c.total = total
	a.resultEpoch++
	a.save()
	return nil
}
