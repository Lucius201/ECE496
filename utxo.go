package main

import (
	"fmt"
	"maps"
)

func cloneSpent(spent map[string]string) map[string]string {
	c := maps.Clone(spent)
	if c == nil {
		c = map[string]string{}
	}
	return c
}

func checkTx(tx Transaction, utxos map[string]TxOutput, spent map[string]string) (int, error) {
	if tx.computeTxID() != tx.TxID {
		return 0, fmt.Errorf("txid does not match the transaction contents")
	}
	if isCoinbase(tx) {
		return 0, fmt.Errorf("a coinbase is only allowed as the first transaction of a block")
	}
	if len(tx.Inputs) == 0 || len(tx.Outputs) == 0 {
		return 0, fmt.Errorf("transaction needs at least one input and one output")
	}

	inputTotal := 0
	seen := map[string]bool{}
	for i, in := range tx.Inputs {
		key := outpointKey(in.PrevTxID, in.OutputIndex)
		if in.CoinbaseHeight != 0 {
			return 0, fmt.Errorf("input %d: coinbase_height is only allowed in a coinbase", i)
		}
		out, exists := utxos[key]
		spender, taken := spent[key]

		if !exists && !taken {
			return 0, fmt.Errorf("check 1 (existence) failed: input %d %s is not a confirmed output", i, shortOutpoint(key))
		}
		if taken {
			return 0, fmt.Errorf("check 2 (double spend) failed: input %d %s is already spent by tx %s", i, shortOutpoint(key), short(spender))
		}
		if seen[key] {
			return 0, fmt.Errorf("check 2 (double spend) failed: input %d spends %s twice in the same tx", i, shortOutpoint(key))
		}
		seen[key] = true

		err := verifyInput(in, tx.TxID, out.ScriptPubKey.RecipientAddress)
		if err != nil {
			return 0, fmt.Errorf("check 3 (authorization) failed: input %d: %v", i, err)
		}
		inputTotal += out.Amount
	}

	outputTotal, err := checkOutputs(tx.Outputs)
	if err != nil {
		return 0, err
	}
	if inputTotal < outputTotal {
		return 0, fmt.Errorf("check 4 (conservation of value) failed: inputs %d < outputs %d", inputTotal, outputTotal)
	}
	return inputTotal - outputTotal, nil
}

func validateBlockTxs(b Block, utxos map[string]TxOutput, spentBy map[string]string) error {
	if len(b.Transactions) == 0 {
		return fmt.Errorf("block has no coinbase transaction")
	}
	coinbase := b.Transactions[0]
	if !isCoinbase(coinbase) {
		return fmt.Errorf("first transaction is not a coinbase")
	}
	if coinbase.computeTxID() != coinbase.TxID {
		return fmt.Errorf("coinbase txid does not match its contents")
	}
	if coinbase.Inputs[0].CoinbaseHeight != b.Index {
		return fmt.Errorf("coinbase height %d does not match block index %d", coinbase.Inputs[0].CoinbaseHeight, b.Index)
	}

	spent := cloneSpent(spentBy)
	fees := 0
	for _, tx := range b.Transactions[1:] {
		if isCoinbase(tx) {
			return fmt.Errorf("block has more than one coinbase")
		}
		fee, err := checkTx(tx, utxos, spent)
		if err != nil {
			return fmt.Errorf("tx %s: %v", short(tx.TxID), err)
		}
		for _, in := range tx.Inputs {
			spent[outpointKey(in.PrevTxID, in.OutputIndex)] = tx.TxID
		}
		fees += fee
	}

	if len(coinbase.Outputs) == 0 {
		return fmt.Errorf("coinbase has no outputs")
	}
	reward, err := checkOutputs(coinbase.Outputs)
	if err != nil {
		return fmt.Errorf("coinbase: %v", err)
	}
	for _, out := range coinbase.Outputs {
		if out.ScriptPubKey.RecipientAddress != b.MinerAddress {
			return fmt.Errorf("coinbase output is not locked to the miner address")
		}
	}
	if reward > blockSubsidy+fees {
		return fmt.Errorf("coinbase pays %d, but the max is %d (subsidy %d + fees %d)", reward, blockSubsidy+fees, blockSubsidy, fees)
	}
	return nil
}

func applyBlock(utxos map[string]TxOutput, spentBy map[string]string, b Block) {
	for _, tx := range b.Transactions {
		if !isCoinbase(tx) {
			for _, in := range tx.Inputs {
				key := outpointKey(in.PrevTxID, in.OutputIndex)
				delete(utxos, key)
				spentBy[key] = tx.TxID
			}
		}
		for i, out := range tx.Outputs {
			utxos[outpointKey(tx.TxID, i)] = out
		}
	}
}
