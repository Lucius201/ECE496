package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
)

type Node struct {
	Mutex      sync.Mutex
	Config     Config
	Address    string
	PrivKey    *btcec.PrivateKey
	Difficulty int
	Chain      []Block
	UTXOs      map[string]TxOutput
	SpentBy    map[string]string
	Mempool    []Transaction

	LastSent      Transaction
	LastSentTotal int
}

func newNode(config Config, address string, priv *btcec.PrivateKey, difficulty int) *Node {
	return &Node{
		Mutex:      sync.Mutex{},
		Config:     config,
		Address:    address,
		PrivKey:    priv,
		Difficulty: difficulty,
		Chain:      []Block{genesisBlock()},
		UTXOs:      map[string]TxOutput{},
		SpentBy:    map[string]string{},
		Mempool:    []Transaction{},
	}
}

func (n *Node) takenOutpoints() map[string]string {
	taken := cloneSpent(n.SpentBy)
	for _, tx := range n.Mempool {
		for _, in := range tx.Inputs {
			taken[outpointKey(in.PrevTxID, in.OutputIndex)] = tx.TxID
		}
	}
	return taken
}

func (n *Node) addToMempool(tx Transaction) (int, error) {
	for _, pending := range n.Mempool {
		if pending.TxID == tx.TxID {
			return 0, fmt.Errorf("tx is already in the mempool")
		}
	}
	fee, err := checkTx(tx, n.UTXOs, n.takenOutpoints())
	if err != nil {
		return 0, err
	}
	n.Mempool = append(n.Mempool, tx)
	return fee, nil
}

func (n *Node) receiveTx(tx Transaction) error {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	fee, err := n.addToMempool(tx)
	if err != nil {
		fmt.Printf("\n[-] TX %s rejected: %v\n", short(tx.TxID), err)
		return err
	}
	fmt.Printf("\n[+] TX %s accepted to mempool (fee %d, %d tx in mempool)\n", short(tx.TxID), fee, len(n.Mempool))
	return nil
}

func (n *Node) confirmBlock(b Block) {
	applyBlock(n.UTXOs, n.SpentBy, b)

	inBlock := map[string]bool{}
	for _, tx := range b.Transactions {
		inBlock[tx.TxID] = true
	}
	kept := []Transaction{}
	spent := cloneSpent(n.SpentBy)
	for _, tx := range n.Mempool {
		if inBlock[tx.TxID] {
			continue
		}
		_, err := checkTx(tx, n.UTXOs, spent)
		if err != nil {
			fmt.Printf("[-] TX %s dropped from mempool: %v\n", short(tx.TxID), err)
			continue
		}
		for _, in := range tx.Inputs {
			spent[outpointKey(in.PrevTxID, in.OutputIndex)] = tx.TxID
		}
		kept = append(kept, tx)
	}
	n.Mempool = kept
}

func (n *Node) mine() (Block, error) {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	fmt.Println("[+] Triggering Mining Cycle on " + n.Config.NodeID + "...")
	tip := n.Chain[len(n.Chain)-1]

	txs := []Transaction{}
	spent := cloneSpent(n.SpentBy)
	fees := 0
	for _, tx := range n.Mempool {
		fee, err := checkTx(tx, n.UTXOs, spent)
		if err != nil {
			fmt.Printf("[-] Skipping TX %s: %v\n", short(tx.TxID), err)
			continue
		}
		for _, in := range tx.Inputs {
			spent[outpointKey(in.PrevTxID, in.OutputIndex)] = tx.TxID
		}
		fees += fee
		txs = append(txs, tx)
	}

	reward := blockSubsidy + fees
	coinbase := newCoinbase(tip.Index+1, n.Address, reward)
	blockTxs := append([]Transaction{coinbase}, txs...)

	newBlock := mineBlock(tip, blockTxs, n.Address, n.Difficulty)

	err := validateBlockTxs(newBlock, n.UTXOs, n.SpentBy)
	if err != nil {
		return Block{}, err
	}
	n.Chain = append(n.Chain, newBlock)
	n.confirmBlock(newBlock)

	fmt.Printf("[+] Block #%d mined. Coinbase: %d -> %s\n", newBlock.Index, reward, n.Address)
	fmt.Printf("[+] Nonce: %d, Block Hash: %s\n", newBlock.Nonce, newBlock.Hash)
	fmt.Printf("[+] %d transaction(s) confirmed, fees: %d (subsidy %d + fees %d = %d)\n",
		len(txs), fees, blockSubsidy, fees, reward)
	return newBlock, nil
}

func (n *Node) receiveBlock(b Block) error {
	n.Mutex.Lock()
	defer n.Mutex.Unlock()

	tip := n.Chain[len(n.Chain)-1]
	err := validateBlock(b, tip, n.Difficulty)
	if err == nil {
		err = validateBlockTxs(b, n.UTXOs, n.SpentBy)
	}
	if err != nil {
		fmt.Printf("\n[-] Block #%d rejected: %v\n", b.Index, err)
		return err
	}

	n.Chain = append(n.Chain, b)
	reward := 0
	for _, out := range b.Transactions[0].Outputs {
		reward += out.Amount
	}
	fmt.Printf("\n[+] Block #%d accepted (hash %s, prev %s), %d tx, coinbase %d -> %s\n",
		b.Index, b.Hash[:16], b.PrevHash[:16], len(b.Transactions), reward, b.MinerAddress)
	n.confirmBlock(b)
	return nil
}

func (n *Node) postToPeers(path string, body []byte, label string) {
	client := &http.Client{Timeout: 60 * time.Second}

	for _, peer := range n.Config.Peers {
		go func(peer string) {
			response, err := client.Post(peer+path, "application/json", bytes.NewReader(body))
			if err != nil {
				fmt.Printf("\n[!] Peer %s unreachable: %v (continuing)\n", peer, err)
				return
			}
			defer response.Body.Close()

			if response.StatusCode != http.StatusOK {
				reason, _ := io.ReadAll(response.Body)
				fmt.Printf("\n[-] Peer %s rejected %s: %s\n", peer, label, strings.TrimSpace(string(reason)))
				return
			}
			fmt.Printf("\n[+] %s sent to %s\n", label, peer)
		}(peer)
	}
}

func (n *Node) broadcastBlock(b Block) {
	body, err := json.Marshal(b)
	if err != nil {
		fmt.Printf("[!] Could not encode block #%d: %v\n", b.Index, err)
		return
	}
	n.postToPeers("/block", body, fmt.Sprintf("Block #%d", b.Index))
}

func (n *Node) broadcastTx(tx Transaction) {
	body, err := json.Marshal(tx)
	if err != nil {
		fmt.Printf("[!] Could not encode TX %s: %v\n", short(tx.TxID), err)
		return
	}
	n.postToPeers("/tx", body, "TX "+short(tx.TxID))
}
