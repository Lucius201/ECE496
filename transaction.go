package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/ecdsa"
)

const blockSubsidy = 50

var zeroTxID = strings.Repeat("0", 64)

type ScriptSig struct {
	Signature string `json:"signature"`
	PublicKey string `json:"public_key"`
}

type TxInput struct {
	PrevTxID       string    `json:"prev_txid"`
	OutputIndex    int       `json:"output_index"`
	CoinbaseHeight int       `json:"coinbase_height,omitempty"`
	ScriptSig      ScriptSig `json:"scriptSig"`
}

type ScriptPubKey struct {
	RecipientAddress string `json:"recipient_address"`
}

type TxOutput struct {
	Amount       int          `json:"amount"`
	ScriptPubKey ScriptPubKey `json:"scriptPubKey"`
}

type Transaction struct {
	TxID    string     `json:"txid"`
	Inputs  []TxInput  `json:"inputs"`
	Outputs []TxOutput `json:"outputs"`
}

func outpointKey(txid string, index int) string {
	return fmt.Sprintf("%s:%d", txid, index)
}

func (tx Transaction) txidInput() string {
	ins := make([]string, 0, len(tx.Inputs))
	for _, in := range tx.Inputs {
		ins = append(ins, fmt.Sprintf("%s:%d:%d", in.PrevTxID, in.OutputIndex, in.CoinbaseHeight))
	}
	outs := make([]string, 0, len(tx.Outputs))
	for _, out := range tx.Outputs {
		outs = append(outs, fmt.Sprintf("%d:%s", out.Amount, out.ScriptPubKey.RecipientAddress))
	}
	return strings.Join(ins, ",") + "|" + strings.Join(outs, ",")
}

func (tx Transaction) computeTxID() string {
	h := sha256.Sum256([]byte(tx.txidInput()))
	return hex.EncodeToString(h[:])
}

func isCoinbase(tx Transaction) bool {
	return len(tx.Inputs) == 1 && tx.Inputs[0].PrevTxID == zeroTxID && tx.Inputs[0].OutputIndex == 0
}

func newCoinbase(height int, miner string, reward int) Transaction {
	tx := Transaction{
		Inputs:  []TxInput{{PrevTxID: zeroTxID, OutputIndex: 0, CoinbaseHeight: height}},
		Outputs: []TxOutput{{Amount: reward, ScriptPubKey: ScriptPubKey{RecipientAddress: miner}}},
	}
	tx.TxID = tx.computeTxID()
	return tx
}

func signTx(tx *Transaction, priv *btcec.PrivateKey) error {
	hash, err := hex.DecodeString(tx.TxID)
	if err != nil {
		return err
	}
	sig := ecdsa.Sign(priv, hash)
	scriptSig := ScriptSig{
		Signature: hex.EncodeToString(sig.Serialize()),
		PublicKey: hex.EncodeToString(priv.PubKey().SerializeCompressed()),
	}
	for i := range tx.Inputs {
		tx.Inputs[i].ScriptSig = scriptSig
	}
	return nil
}

func verifyInput(in TxInput, txid string, lockAddress string) error {
	pubBytes, err := hex.DecodeString(in.ScriptSig.PublicKey)
	if err != nil {
		return fmt.Errorf("public key is not hex")
	}
	pub, err := btcec.ParsePubKey(pubBytes)
	if err != nil {
		return fmt.Errorf("public key is not a valid secp256k1 point")
	}

	lockHash, err := decodeAddress(lockAddress)
	if err != nil {
		return err
	}
	if !bytes.Equal(hash160(pubBytes), lockHash) {
		return fmt.Errorf("public key does not hash to the lock address %s", lockAddress)
	}

	sigBytes, err := hex.DecodeString(in.ScriptSig.Signature)
	if err != nil {
		return fmt.Errorf("signature is not hex")
	}
	sig, err := ecdsa.ParseDERSignature(sigBytes)
	if err != nil {
		return fmt.Errorf("signature is not valid DER")
	}
	hash, err := hex.DecodeString(txid)
	if err != nil {
		return fmt.Errorf("txid is not hex")
	}
	if !sig.Verify(hash, pub) {
		return fmt.Errorf("ECDSA signature is invalid for this txid")
	}
	return nil
}

func checkOutputs(outputs []TxOutput) (int, error) {
	total := 0
	for i, out := range outputs {
		if out.Amount <= 0 {
			return 0, fmt.Errorf("output %d: amount %d is not a positive integer", i, out.Amount)
		}
		if out.Amount > math.MaxInt-total {
			return 0, fmt.Errorf("output %d: amount overflow", i)
		}
		_, err := decodeAddress(out.ScriptPubKey.RecipientAddress)
		if err != nil {
			return 0, fmt.Errorf("output %d: %v", i, err)
		}
		total += out.Amount
	}
	return total, nil
}
