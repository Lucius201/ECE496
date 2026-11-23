package main

import (
	"encoding/hex"
	"fmt"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/ecdsa"
)

func (n *Node) buildPayment(recipient string, amount int, fee int) (Transaction, int, error) {
	if amount <= 0 {
		return Transaction{}, 0, fmt.Errorf("amount must be a positive integer")
	}
	if fee < 0 {
		return Transaction{}, 0, fmt.Errorf("fee must be >= 0")
	}
	_, err := decodeAddress(recipient)
	if err != nil {
		return Transaction{}, 0, fmt.Errorf("invalid recipient: %v", err)
	}

	taken := n.takenOutpoints()
	tx := Transaction{}
	total := 0
	for _, key := range sortedKeys(n.UTXOs) {
		out := n.UTXOs[key]
		if out.ScriptPubKey.RecipientAddress != n.Address {
			continue
		}
		if _, isTaken := taken[key]; isTaken {
			continue
		}
		txid, index, err := parseOutpoint(key)
		if err != nil {
			return Transaction{}, 0, err
		}
		tx.Inputs = append(tx.Inputs, TxInput{PrevTxID: txid, OutputIndex: index})
		total += out.Amount
		if total >= amount+fee {
			break
		}
	}
	if total < amount+fee {
		return Transaction{}, 0, fmt.Errorf("insufficient funds: %d spendable, need %d (%d + fee %d)", total, amount+fee, amount, fee)
	}

	tx.Outputs = []TxOutput{{Amount: amount, ScriptPubKey: ScriptPubKey{RecipientAddress: recipient}}}
	change := total - amount - fee
	if change > 0 {
		tx.Outputs = append(tx.Outputs, TxOutput{Amount: change, ScriptPubKey: ScriptPubKey{RecipientAddress: n.Address}})
	}

	tx.TxID = tx.computeTxID()
	err = signTx(&tx, n.PrivKey)
	if err != nil {
		return Transaction{}, 0, err
	}
	return tx, total, nil
}

func (n *Node) send(recipient string, amount int, fee int) (Transaction, error) {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	tx, total, err := n.buildPayment(recipient, amount, fee)
	if err != nil {
		return Transaction{}, err
	}
	_, err = n.addToMempool(tx)
	if err != nil {
		return Transaction{}, err
	}
	n.LastSent = tx
	n.LastSentTotal = total

	fmt.Printf("[+] TX %s: inputs %d, pays %d -> %s, change %d, fee %d\n",
		short(tx.TxID), total, amount, recipient, total-amount-fee, fee)
	return tx, nil
}

func (n *Node) doubleSpend(recipient string) (Transaction, error) {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	if n.LastSent.TxID == "" {
		return Transaction{}, fmt.Errorf("nothing sent yet, use send first")
	}
	_, err := decodeAddress(recipient)
	if err != nil {
		return Transaction{}, fmt.Errorf("invalid recipient: %v", err)
	}

	tx := Transaction{}
	for _, in := range n.LastSent.Inputs {
		tx.Inputs = append(tx.Inputs, TxInput{PrevTxID: in.PrevTxID, OutputIndex: in.OutputIndex})
	}
	tx.Outputs = []TxOutput{{Amount: n.LastSentTotal, ScriptPubKey: ScriptPubKey{RecipientAddress: recipient}}}
	tx.TxID = tx.computeTxID()
	err = signTx(&tx, n.PrivKey)
	if err != nil {
		return Transaction{}, err
	}
	fmt.Printf("[!] Double spend: TX %s re-spends the inputs of TX %s, %d -> %s\n",
		short(tx.TxID), short(n.LastSent.TxID), n.LastSentTotal, recipient)
	return tx, nil
}

func (n *Node) badSignature(recipient string, amount int, fee int) (Transaction, error) {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	tx, _, err := n.buildPayment(recipient, amount, fee)
	if err != nil {
		return Transaction{}, err
	}
	wrongKey, err := btcec.NewPrivateKey()
	if err != nil {
		return Transaction{}, err
	}
	hash, err := hex.DecodeString(tx.TxID)
	if err != nil {
		return Transaction{}, err
	}
	badSig := hex.EncodeToString(ecdsa.Sign(wrongKey, hash).Serialize())
	for i := range tx.Inputs {
		tx.Inputs[i].ScriptSig.Signature = badSig
	}
	fmt.Printf("[!] Bad signature: TX %s is signed with a random key instead of %s's key\n", short(tx.TxID), n.Config.NodeID)
	return tx, nil
}
