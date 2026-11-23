package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

type Block struct {
	Index        int           `json:"index"`
	Timestamp    string        `json:"timestamp"`
	PrevHash     string        `json:"prev_hash"`
	Transactions []Transaction `json:"transactions"`
	Nonce        uint64        `json:"nonce"`
	MinerAddress string        `json:"miner_address"`
	Hash         string        `json:"hash"`
}

func genesisBlock() Block {
	g := Block{
		Index:        0,
		PrevHash:     strings.Repeat("0", 64),
		Timestamp:    "2026-01-01T00:00:00Z",
		Transactions: []Transaction{},
		Nonce:        0,
		MinerAddress: "GENESIS",
	}
	g.Hash = g.computeHash()
	return g
}

func (b Block) computeHash() string {
	h := sha256.Sum256([]byte(b.hashInput()))
	return hex.EncodeToString(h[:])
}

func (b Block) hashInput() string {
	txids := make([]string, 0, len(b.Transactions))
	for _, tx := range b.Transactions {
		txids = append(txids, tx.TxID)
	}
	txidJSON, _ := json.Marshal(txids)
	return fmt.Sprintf("%d|%s|%s|%s|%d|%s", b.Index, b.Timestamp, b.PrevHash, txidJSON, b.Nonce, b.MinerAddress)
}
