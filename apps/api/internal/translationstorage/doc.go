// Package translationstorage stores exact-version translations and attempt
// history. It has no provider, scheduler or HTTP mutation endpoint. Production
// constructors use current source admission; the reader uses its read-only lookup.
package translationstorage
