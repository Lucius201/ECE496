package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/ripemd160"
)

const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func sha256Sum(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

func ripemd160Sum(b []byte) []byte {
	h := ripemd160.New()
	h.Write(b)
	return h.Sum(nil)
}

func hash160(b []byte) []byte {
	return ripemd160Sum(sha256Sum(b))
}

func base58Encode(input []byte) string {
	x := new(big.Int).SetBytes(input)
	base := big.NewInt(58)
	mod := new(big.Int)

	var out []byte
	for x.Sign() > 0 {
		x.DivMod(x, base, mod)
		out = append(out, alphabet[mod.Int64()])
	}

	for _, b := range input {
		if b != 0 {
			break
		}
		out = append(out, alphabet[0])
	}

	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

func base58Decode(s string) ([]byte, error) {
	x := new(big.Int)
	base := big.NewInt(58)
	for _, r := range s {
		digit := strings.IndexRune(alphabet, r)
		if digit < 0 {
			return nil, fmt.Errorf("invalid Base58 character %q", r)
		}
		x.Mul(x, base)
		x.Add(x, big.NewInt(int64(digit)))
	}

	zeros := 0
	for zeros < len(s) && s[zeros] == '1' {
		zeros++
	}
	return append(make([]byte, zeros), x.Bytes()...), nil
}

func decodeAddress(addr string) ([]byte, error) {
	payload, err := base58Decode(addr)
	if err != nil {
		return nil, fmt.Errorf("address %q: %v", addr, err)
	}
	if len(payload) != 25 {
		return nil, fmt.Errorf("address %q: wrong length", addr)
	}
	if payload[0] != 0x00 {
		return nil, fmt.Errorf("address %q: version byte is not 0x00", addr)
	}
	checksum := sha256Sum(sha256Sum(payload[:21]))[:4]
	if !bytes.Equal(checksum, payload[21:]) {
		return nil, fmt.Errorf("address %q: bad checksum", addr)
	}
	return payload[1:21], nil
}

func addressFromPubKey(pub []byte) string {
	pubKeyHash := hash160(pub)
	version := []byte{0x00}
	versioned := append(version, pubKeyHash...)
	checksum := sha256Sum(sha256Sum(versioned))[:4]
	payload := append(versioned, checksum...)
	return base58Encode(payload)
}

func matchesVanity(addr, prefix string) bool {
	if len(addr) < 1+len(prefix) {
		return false
	}
	return strings.EqualFold(addr[1:1+len(prefix)], prefix)
}
