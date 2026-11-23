package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func isOnlyAlphabet(s string) bool {
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func short(id string) string {
	if len(id) < 12 {
		return id
	}
	return id[:4] + "..." + id[len(id)-2:]
}

func shortOutpoint(key string) string {
	txid, index, _ := strings.Cut(key, ":")
	return short(txid) + ":" + index
}

func parseOutpoint(key string) (string, int, error) {
	txid, indexText, found := strings.Cut(key, ":")
	if !found {
		return "", 0, fmt.Errorf("bad outpoint %q", key)
	}
	index, err := strconv.Atoi(indexText)
	if err != nil {
		return "", 0, fmt.Errorf("bad outpoint %q", key)
	}
	return txid, index, nil
}

func sortedKeys(utxos map[string]TxOutput) []string {
	keys := make([]string, 0, len(utxos))
	for key := range utxos {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func parseSendArgs(args []string) (string, int, int, error) {
	if len(args) != 2 && len(args) != 4 {
		return "", 0, 0, fmt.Errorf("wrong number of arguments")
	}
	amount, err := strconv.Atoi(args[1])
	if err != nil {
		return "", 0, 0, fmt.Errorf("amount %q is not a whole number", args[1])
	}
	fee := 0
	if len(args) == 4 {
		if args[2] != "--fee" {
			return "", 0, 0, fmt.Errorf("expected --fee, got %q", args[2])
		}
		fee, err = strconv.Atoi(args[3])
		if err != nil {
			return "", 0, 0, fmt.Errorf("fee %q is not a whole number", args[3])
		}
	}
	return args[0], amount, fee, nil
}
