package main

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
)

func testNode(t *testing.T, keyByte byte, id string) *Node {
	t.Helper()
	keyBytes := make([]byte, 32)
	keyBytes[31] = keyByte
	priv, pub := btcec.PrivKeyFromBytes(keyBytes)
	config := Config{NodeID: id, Port: 1, Peers: []string{}, Keypair: "unused.json"}
	return newNode(config, addressFromPubKey(pub.SerializeCompressed()), priv, 1)
}

func expectError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error containing %q, got nil", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("expected an error containing %q, got %q", want, err)
	}
}

func copyTx(tx Transaction) Transaction {
	c := tx
	c.Inputs = append([]TxInput{}, tx.Inputs...)
	c.Outputs = append([]TxOutput{}, tx.Outputs...)
	return c
}

func resign(t *testing.T, tx *Transaction, priv *btcec.PrivateKey) {
	t.Helper()
	tx.TxID = tx.computeTxID()
	err := signTx(tx, priv)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGenesisHash(t *testing.T) {
	want := "f5b6744df99b60160d7b8ac0892db664e88179f33b2f7574eff011f9175891ba"
	got := genesisBlock().Hash
	if got != want {
		t.Fatalf("genesis hash = %s, want %s", got, want)
	}
}

func TestDecodeAddress(t *testing.T) {
	h, err := decodeAddress("1BgGZ9tcN4rm9KBzDn7KprQz87SZ26SAMH")
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(h) != "751e76e8199196d454941c45d1b3a323f1433bd6" {
		t.Fatalf("hash160 = %x", h)
	}

	_, err = decodeAddress("1BgGZ9tcN4rm9KBzDn7KprQz87SZ26SAMJ")
	expectError(t, err, "bad checksum")
	_, err = decodeAddress("1BgGZ9tcN4rm9KBzDn7KprQz87SZ26SAM0")
	expectError(t, err, "invalid Base58")
}

func TestSignAndVerify(t *testing.T) {
	node1 := testNode(t, 1, "Node1")
	tx := Transaction{
		Inputs:  []TxInput{{PrevTxID: strings.Repeat("ab", 32), OutputIndex: 0}},
		Outputs: []TxOutput{{Amount: 5, ScriptPubKey: ScriptPubKey{RecipientAddress: node1.Address}}},
	}
	resign(t, &tx, node1.PrivKey)

	err := verifyInput(tx.Inputs[0], tx.TxID, node1.Address)
	if err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	err = verifyInput(tx.Inputs[0], strings.Repeat("cd", 32), node1.Address)
	expectError(t, err, "ECDSA signature is invalid")
}

func TestHappyPath(t *testing.T) {
	node1 := testNode(t, 1, "Node1")
	node2 := testNode(t, 2, "Node2")

	b1, err := node1.mine()
	if err != nil {
		t.Fatal(err)
	}
	err = node2.receiveBlock(b1)
	if err != nil {
		t.Fatal(err)
	}
	balance, _ := node1.balanceOf(node1.Address)
	if balance != 50 {
		t.Fatalf("Node1 balance after block 1 = %d, want 50", balance)
	}

	tx, err := node1.send(node2.Address, 20, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tx.Outputs) != 2 || tx.Outputs[0].Amount != 20 || tx.Outputs[1].Amount != 29 {
		t.Fatalf("unexpected outputs %+v", tx.Outputs)
	}
	err = node2.receiveTx(tx)
	if err != nil {
		t.Fatal(err)
	}
	expectError(t, node2.receiveTx(tx), "already in the mempool")

	doubleSpend, err := node1.doubleSpend(node1.Address)
	if err != nil {
		t.Fatal(err)
	}
	expectError(t, node2.receiveTx(doubleSpend), "check 2")

	b2, err := node1.mine()
	if err != nil {
		t.Fatal(err)
	}
	if len(b2.Transactions) != 2 || b2.Transactions[0].Outputs[0].Amount != 51 {
		t.Fatalf("block 2 should hold coinbase 51 + the payment, got %+v", b2.Transactions)
	}
	err = node2.receiveBlock(b2)
	if err != nil {
		t.Fatal(err)
	}
	if len(node1.Mempool) != 0 || len(node2.Mempool) != 0 {
		t.Fatalf("mempools should be empty after block 2")
	}
	for _, n := range []*Node{node1, node2} {
		balance1, _ := n.balanceOf(node1.Address)
		balance2, _ := n.balanceOf(node2.Address)
		if balance1 != 80 || balance2 != 20 {
			t.Fatalf("%s sees balances %d / %d, want 80 / 20", n.Config.NodeID, balance1, balance2)
		}
	}

	expectError(t, node2.receiveTx(doubleSpend), "check 2")

	bad, err := node1.badSignature(node2.Address, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	expectError(t, node2.receiveTx(bad), "check 3")
}

func TestCheckTxRules(t *testing.T) {
	node1 := testNode(t, 1, "Node1")
	node2 := testNode(t, 2, "Node2")
	_, err := node1.mine()
	if err != nil {
		t.Fatal(err)
	}
	valid, _, err := node1.buildPayment(node2.Address, 20, 1)
	if err != nil {
		t.Fatal(err)
	}
	fee, err := checkTx(valid, node1.UTXOs, node1.takenOutpoints())
	if err != nil || fee != 1 {
		t.Fatalf("valid tx: fee %d, err %v", fee, err)
	}

	t.Run("changed amount, old txid", func(t *testing.T) {
		tx := copyTx(valid)
		tx.Outputs[0].Amount = 40
		_, err := checkTx(tx, node1.UTXOs, node1.takenOutpoints())
		expectError(t, err, "txid does not match")
	})
	t.Run("changed amount, new txid, old signature", func(t *testing.T) {
		tx := copyTx(valid)
		tx.Outputs[0].Amount = 21
		tx.TxID = tx.computeTxID()
		_, err := checkTx(tx, node1.UTXOs, node1.takenOutpoints())
		expectError(t, err, "check 3")
	})
	t.Run("unknown outpoint", func(t *testing.T) {
		tx := copyTx(valid)
		tx.Inputs[0].PrevTxID = strings.Repeat("ab", 32)
		resign(t, &tx, node1.PrivKey)
		_, err := checkTx(tx, node1.UTXOs, node1.takenOutpoints())
		expectError(t, err, "check 1")
	})
	t.Run("outpoint already spent by the mempool", func(t *testing.T) {
		spent := map[string]string{outpointKey(valid.Inputs[0].PrevTxID, valid.Inputs[0].OutputIndex): "other"}
		_, err := checkTx(valid, node1.UTXOs, spent)
		expectError(t, err, "check 2")
	})
	t.Run("same outpoint twice in one tx", func(t *testing.T) {
		tx := copyTx(valid)
		tx.Inputs = append(tx.Inputs, tx.Inputs[0])
		resign(t, &tx, node1.PrivKey)
		_, err := checkTx(tx, node1.UTXOs, node1.takenOutpoints())
		expectError(t, err, "twice")
	})
	t.Run("signed by someone else", func(t *testing.T) {
		tx := copyTx(valid)
		resign(t, &tx, node2.PrivKey)
		_, err := checkTx(tx, node1.UTXOs, node1.takenOutpoints())
		expectError(t, err, "does not hash to the lock address")
	})
	t.Run("outputs bigger than inputs", func(t *testing.T) {
		tx := copyTx(valid)
		tx.Outputs[0].Amount = 30
		resign(t, &tx, node1.PrivKey)
		_, err := checkTx(tx, node1.UTXOs, node1.takenOutpoints())
		expectError(t, err, "check 4")
	})
	t.Run("zero and negative amounts", func(t *testing.T) {
		for _, amount := range []int{0, -5} {
			tx := copyTx(valid)
			tx.Outputs[0].Amount = amount
			resign(t, &tx, node1.PrivKey)
			_, err := checkTx(tx, node1.UTXOs, node1.takenOutpoints())
			expectError(t, err, "not a positive integer")
		}
	})

	tip := node1.Chain[len(node1.Chain)-1]
	t.Run("block: coinbase too big", func(t *testing.T) {
		b := mineBlock(tip, []Transaction{newCoinbase(2, node1.Address, 51)}, node1.Address, 1)
		expectError(t, validateBlockTxs(b, node1.UTXOs, node1.SpentBy), "coinbase pays 51")
	})
	t.Run("block: coinbase with wrong height", func(t *testing.T) {
		b := mineBlock(tip, []Transaction{newCoinbase(1, node1.Address, 50)}, node1.Address, 1)
		expectError(t, validateBlockTxs(b, node1.UTXOs, node1.SpentBy), "coinbase height")
	})
	t.Run("block: no coinbase first", func(t *testing.T) {
		b := mineBlock(tip, []Transaction{valid}, node1.Address, 1)
		expectError(t, validateBlockTxs(b, node1.UTXOs, node1.SpentBy), "not a coinbase")
	})
	t.Run("block: same outpoint spent by two txs", func(t *testing.T) {
		second := copyTx(valid)
		second.Outputs = []TxOutput{{Amount: 50, ScriptPubKey: ScriptPubKey{RecipientAddress: node1.Address}}}
		resign(t, &second, node1.PrivKey)
		txs := []Transaction{newCoinbase(2, node1.Address, 50), valid, second}
		b := mineBlock(tip, txs, node1.Address, 1)
		expectError(t, validateBlockTxs(b, node1.UTXOs, node1.SpentBy), "check 2")
	})
	t.Run("block: valid", func(t *testing.T) {
		txs := []Transaction{newCoinbase(2, node1.Address, 51), valid}
		b := mineBlock(tip, txs, node1.Address, 1)
		err := validateBlockTxs(b, node1.UTXOs, node1.SpentBy)
		if err != nil {
			t.Fatal(err)
		}
	})
}
