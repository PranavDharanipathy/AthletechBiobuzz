package jrt

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"hash"
	"strings"
)

type MessageDigest struct{ h hash.Hash }

func MessageDigest_getInstance(name string) *MessageDigest {
	nn(name)
	switch strings.ToUpper(name) {
	case "SHA-256":
		return &MessageDigest{sha256.New()}
	case "SHA-1", "SHA", "SHA1":
		return &MessageDigest{sha1.New()}
	case "MD5":
		return &MessageDigest{md5.New()}
	case "SHA-512":
		return &MessageDigest{sha512.New()}
	}
	panic(NewNoSuchAlgorithmException_String(name + " MessageDigest not available"))
}

func (m *MessageDigest) Update(b []byte) { m.h.Write(b) }

func (m *MessageDigest) Digest_() []byte {
	d := m.h.Sum(nil)
	m.h.Reset()
	return d
}

func (m *MessageDigest) Digest(b []byte) []byte {
	m.h.Write(b)
	return m.Digest_()
}
