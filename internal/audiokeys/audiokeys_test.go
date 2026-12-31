package audiokeys

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"aria.fm/internal/store"
)

func open(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func keeper(t *testing.T, st Store, master byte) *Keeper {
	t.Helper()
	k, err := New(st, bytes.Repeat([]byte{master}, MasterLen))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func fileHex(n byte) string { return strings.Repeat(hex.EncodeToString([]byte{n}), FileLen) }
func keyHex(n byte) string  { return strings.Repeat(hex.EncodeToString([]byte{n}), KeyLen) }

func record(file, key byte) []byte {
	return append(bytes.Repeat([]byte{file}, FileLen), bytes.Repeat([]byte{key}, KeyLen)...)
}

func learn(t *testing.T, k *Keeper, file, key byte) {
	t.Helper()
	if err := k.Learned(fileHex(file), keyHex(key)); err != nil {
		t.Fatal(err)
	}
}

func rows(t *testing.T, st *store.Store) []store.SealedKey {
	t.Helper()
	r, err := st.AudioKeys()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAKeptKeyComesBackForTheEngine(t *testing.T) {
	st := open(t)
	k := keeper(t, st, 1)
	learn(t, k, 0xa1, 0x07)
	learn(t, k, 0xa1, 0x08) // a new key for the same file replaces it

	records, kept, dropped, err := k.Load()
	if err != nil {
		t.Fatal(err)
	}
	if kept != 1 || dropped != 0 || !bytes.Equal(records, record(0xa1, 0x08)) {
		t.Fatalf("kept %d dropped %d records %x; want the one replaced key", kept, dropped, records)
	}
}

func TestNoPlainKeyIsWritten(t *testing.T) {
	st := open(t)
	learn(t, keeper(t, st, 1), 0xa1, 0x07)

	for _, r := range rows(t, st) {
		if bytes.Contains(r.Sealed, bytes.Repeat([]byte{0x07}, KeyLen)) {
			t.Fatalf("sealed row holds the plain key: %x", r.Sealed)
		}
	}
}

func TestARowThatDoesNotOpenIsDroppedAndTheRestKept(t *testing.T) {
	cases := map[string]func(t *testing.T, st *store.Store) *Keeper{
		"another master key": func(t *testing.T, st *store.Store) *Keeper {
			return keeper(t, st, 2)
		},
		"moved to another file": func(t *testing.T, st *store.Store) *Keeper {
			r := rows(t, st)[0]
			_ = st.DeleteAudioKey(r.File)
			if err := st.PutAudioKey(bytes.Repeat([]byte{0xb2}, FileLen), r.Sealed); err != nil {
				t.Fatal(err)
			}
			return keeper(t, st, 1)
		},
		"cut short": func(t *testing.T, st *store.Store) *Keeper {
			r := rows(t, st)[0]
			if err := st.PutAudioKey(r.File, r.Sealed[:len(r.Sealed)-3]); err != nil {
				t.Fatal(err)
			}
			return keeper(t, st, 1)
		},
		"one byte changed": func(t *testing.T, st *store.Store) *Keeper {
			r := rows(t, st)[0]
			r.Sealed[len(r.Sealed)/2] ^= 0x01
			if err := st.PutAudioKey(r.File, r.Sealed); err != nil {
				t.Fatal(err)
			}
			return keeper(t, st, 1)
		},
		"empty": func(t *testing.T, st *store.Store) *Keeper {
			r := rows(t, st)[0]
			if err := st.PutAudioKey(r.File, []byte{}); err != nil {
				t.Fatal(err)
			}
			return keeper(t, st, 1)
		},
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			st := open(t)
			learn(t, keeper(t, st, 1), 0xa1, 0x07)
			k := spoil(t, st)
			if name != "another master key" {
				learn(t, k, 0xc3, 0x09) // a good row beside the spoiled one
			}

			records, _, dropped, err := k.Load()
			if err != nil {
				t.Fatal(err)
			}
			if dropped != 1 {
				t.Fatalf("dropped %d rows, want 1", dropped)
			}
			if bytes.Contains(records, bytes.Repeat([]byte{0x07}, KeyLen)) {
				t.Fatalf("the spoiled key reached the engine: %x", records)
			}
			if name != "another master key" && !bytes.Equal(records, record(0xc3, 0x09)) {
				t.Fatalf("records %x, want only the good row", records)
			}
			if n := len(rows(t, st)); n != len(records)/RecordLen {
				t.Fatalf("%d rows left, want the spoiled one deleted", n)
			}
		})
	}
}

func TestAForgottenKeyIsDeleted(t *testing.T) {
	st := open(t)
	k := keeper(t, st, 1)
	learn(t, k, 0xa1, 0x07)

	if err := k.Forgotten(fileHex(0xa1)); err != nil {
		t.Fatal(err)
	}
	if n := len(rows(t, st)); n != 0 {
		t.Fatalf("%d rows left after forgetting", n)
	}
}

func TestClearDropsEveryKey(t *testing.T) {
	st := open(t)
	k := keeper(t, st, 1)
	learn(t, k, 0xa1, 0x07)
	learn(t, k, 0xa2, 0x08)

	if err := k.Clear(); err != nil {
		t.Fatal(err)
	}
	if n := len(rows(t, st)); n != 0 {
		t.Fatalf("%d rows left after clearing", n)
	}
}

func TestMalformedInputIsRefused(t *testing.T) {
	k := keeper(t, open(t), 1)
	for _, c := range []struct{ file, key string }{
		{fileHex(1)[:38], keyHex(1)},
		{fileHex(1), keyHex(1)[:30]},
		{"zz" + fileHex(1)[2:], keyHex(1)},
	} {
		if err := k.Learned(c.file, c.key); err == nil {
			t.Errorf("Learned(%q, %q) kept a malformed key", c.file, c.key)
		}
	}
	if _, err := New(open(t), make([]byte, 16)); err == nil {
		t.Error("a short master key was taken")
	}
}
