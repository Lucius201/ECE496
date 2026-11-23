package main

import (
	"fmt"
	"strings"
)

func (n *Node) balanceOf(address string) (int, []string) {
	total := 0
	parts := []string{}
	for _, key := range sortedKeys(n.UTXOs) {
		out := n.UTXOs[key]
		if out.ScriptPubKey.RecipientAddress != address {
			continue
		}
		total += out.Amount
		parts = append(parts, fmt.Sprintf("%s = %d", shortOutpoint(key), out.Amount))
	}
	return total, parts
}

func (n *Node) printBalance(address string) {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	total, parts := n.balanceOf(address)
	if len(parts) == 0 {
		parts = []string{"none"}
	}
	if address != n.Address {
		fmt.Println("[+] Balance of", address)
	}
	fmt.Printf("[+] %d (UTXOs: %s)\n", total, strings.Join(parts, ", "))

	pending := 0
	taken := n.takenOutpoints()
	for _, key := range sortedKeys(n.UTXOs) {
		out := n.UTXOs[key]
		if _, isTaken := taken[key]; isTaken && out.ScriptPubKey.RecipientAddress == address {
			pending += out.Amount
		}
	}
	if pending > 0 {
		fmt.Printf("[*] %d of it is being spent by an unconfirmed mempool tx\n", pending)
	}
}

func (n *Node) printUTXOs() {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	taken := n.takenOutpoints()
	fmt.Printf("[+] Confirmed UTXO set: %d output(s)\n", len(n.UTXOs))
	for _, key := range sortedKeys(n.UTXOs) {
		out := n.UTXOs[key]
		note := ""
		if out.ScriptPubKey.RecipientAddress == n.Address {
			note += " (mine)"
		}
		if _, isTaken := taken[key]; isTaken {
			note += " (spent in mempool)"
		}
		fmt.Printf("    %s = %d -> %s%s\n", shortOutpoint(key), out.Amount, out.ScriptPubKey.RecipientAddress, note)
	}
}

func (n *Node) printMempool() {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	fmt.Printf("[+] Mempool: %d transaction(s)\n", len(n.Mempool))
	for _, tx := range n.Mempool {
		inputTotal := 0
		for _, in := range tx.Inputs {
			inputTotal += n.UTXOs[outpointKey(in.PrevTxID, in.OutputIndex)].Amount
		}
		outputTotal := 0
		for _, out := range tx.Outputs {
			outputTotal += out.Amount
		}
		fmt.Printf("    TX %s (fee %d)\n", short(tx.TxID), inputTotal-outputTotal)
		for _, in := range tx.Inputs {
			key := outpointKey(in.PrevTxID, in.OutputIndex)
			fmt.Printf("      in  %s = %d\n", shortOutpoint(key), n.UTXOs[key].Amount)
		}
		for i, out := range tx.Outputs {
			fmt.Printf("      out %d: %d -> %s\n", i, out.Amount, out.ScriptPubKey.RecipientAddress)
		}
	}
}

func (n *Node) printChain() {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	for _, b := range n.Chain {
		fmt.Printf("[#%d] hash=%s prev=%s nonce=%d time=%s txs=%d\n",
			b.Index, b.Hash[:16], b.PrevHash[:16], b.Nonce, b.Timestamp, len(b.Transactions))
		for _, tx := range b.Transactions {
			outs := []string{}
			for _, out := range tx.Outputs {
				outs = append(outs, fmt.Sprintf("%d -> %s", out.Amount, out.ScriptPubKey.RecipientAddress))
			}
			kind := "TX"
			if isCoinbase(tx) {
				kind = "Coinbase"
			}
			fmt.Printf("      %s %s: %s\n", kind, short(tx.TxID), strings.Join(outs, ", "))
		}
	}
}
