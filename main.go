package main

import (
	"bufio"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/btcsuite/btcd/btcec/v2"
)

func main() {
	var prefix string
	var configPath string
	var difficulty int
	var err error
	var address string
	var priv *btcec.PrivateKey

	flag.StringVar(&configPath, "config", "node1.json", "Path to the node config")
	flag.StringVar(&prefix, "vanity-prefix", "LUC", "Vanity prefix for the Bitcoin address")
	flag.IntVar(&difficulty, "difficulty", 4, "Leading hex zeros for PoW")
	flag.Parse()

	prefix = strings.ToUpper(prefix)
	if len(prefix) != 3 || !isOnlyAlphabet(prefix) {
		log.Fatalf("invalid vanity prefix: %q. must be 3 letters A-Z.", prefix)
	}

	config, err := loadConfig(configPath)
	if err != nil {
		log.Fatal(err)
	}

	if difficulty < 1 || difficulty > 8 {
		log.Fatalf("difficulty must be 1-8, got %d", difficulty)
	}

	keypair, err := loadKeypair(config.Keypair)

	if errors.Is(err, os.ErrNotExist) {
		if config.Vanity {
			fmt.Printf("[+] No %s found, searching for prefix %q...\n", config.Keypair, prefix)
		} else {
			fmt.Printf("[+] No %s found, generating a new keypair...\n", config.Keypair)
		}

		attempts := 0

		for {
			priv, err = btcec.NewPrivateKey()
			if err != nil {
				log.Fatal(err)
			}

			address = addressFromPubKey(priv.PubKey().SerializeCompressed())
			attempts++

			if !config.Vanity || matchesVanity(address, prefix) {
				break
			}
		}

		privBytes := priv.Serialize()
		pubBytes := priv.PubKey().SerializeCompressed()

		fmt.Printf("[+] Keypair found after %d attempt(s), saved to %s\n", attempts, config.Keypair)

		keypair = Keypair{
			PrivateKeyHex: hex.EncodeToString(privBytes),
			PublicKeyHex:  hex.EncodeToString(pubBytes),
			Address:       address,
		}

		err = saveKeypair(config.Keypair, keypair)
		if err != nil {
			log.Fatal(err)
		}
	} else if err != nil {
		log.Fatal(err)
	} else {
		fmt.Printf("[+] Loading keypair from %s... (Found existing keypair)\n", config.Keypair)
	}

	privBytes, err := hex.DecodeString(keypair.PrivateKeyHex)
	if err != nil {
		log.Fatal(err)
	}
	priv, pub := btcec.PrivKeyFromBytes(privBytes)
	if addressFromPubKey(pub.SerializeCompressed()) != keypair.Address {
		log.Fatalf("%s: address does not match private key", config.Keypair)
	}

	fmt.Println("[+] Public Address :", keypair.Address)
	if config.Vanity {
		if !matchesVanity(keypair.Address, prefix) {
			log.Fatalf("%s address %s does not match prefix %q", config.Keypair, keypair.Address, prefix)
		}
		fmt.Printf("[+] Prefix Status : MATCH FOUND (%q matches %q case-insensitive)\n", keypair.Address[1:4], prefix)
	} else {
		fmt.Println("[+] Prefix Status : not required for", config.NodeID)
	}
	fmt.Println("[+] Node Identity initialized successfully.")
	fmt.Printf("[+] Mining Difficulty : %d leading zeros (%q)\n", difficulty, strings.Repeat("0", difficulty)+"...")

	node := newNode(config, keypair.Address, priv, difficulty)

	fmt.Println("[+] Genesis Hash :", node.Chain[0].Hash)

	http.HandleFunc("/block", node.handleBlock)
	http.HandleFunc("/tx", node.handleTx)
	addr := fmt.Sprintf(":%d", config.Port)
	fmt.Printf("[+] %s listening on %s, peers: %v\n", config.NodeID, addr, config.Peers)
	fmt.Println("[*] Type help for the list of commands")

	go func() {
		log.Fatal(http.ListenAndServe(addr, nil))
	}()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print(config.NodeID + "> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		command, args := fields[0], fields[1:]

		switch command {
		case "mine":
			b, err := node.mine()
			if err != nil {
				fmt.Println("[-] Mining failed:", err)
				continue
			}
			node.broadcastBlock(b)

		case "send":
			recipient, amount, fee, err := parseSendArgs(args)
			if err != nil {
				fmt.Println("[-]", err)
				fmt.Println("[*] Usage: send <address> <amount> [--fee N]")
				continue
			}
			tx, err := node.send(recipient, amount, fee)
			if err != nil {
				fmt.Println("[-] Send failed:", err)
				continue
			}
			fmt.Printf("[+] TX %s accepted to mempool, broadcast to %d peers\n", short(tx.TxID), len(config.Peers))
			node.broadcastTx(tx)

		case "balance":
			if len(args) > 1 {
				fmt.Println("[*] Usage: balance [address]")
				continue
			}
			who := node.Address
			if len(args) == 1 {
				who = args[0]
			}
			node.printBalance(who)

		case "utxos":
			node.printUTXOs()

		case "mempool":
			node.printMempool()

		case "chain":
			node.printChain()

		case "address":
			fmt.Println("[+] Address:", node.Address)

		case "doublespend":
			if len(args) != 1 {
				fmt.Println("[*] Usage: doublespend <address>")
				continue
			}
			tx, err := node.doubleSpend(args[0])
			if err != nil {
				fmt.Println("[-] Double spend demo failed:", err)
				continue
			}
			node.receiveTx(tx)
			fmt.Println("[!] Sending it to the peers anyway, so they can reject it too")
			node.broadcastTx(tx)

		case "badsig":
			recipient, amount, fee, err := parseSendArgs(args)
			if err != nil {
				fmt.Println("[-]", err)
				fmt.Println("[*] Usage: badsig <address> <amount> [--fee N]")
				continue
			}
			tx, err := node.badSignature(recipient, amount, fee)
			if err != nil {
				fmt.Println("[-] Bad signature demo failed:", err)
				continue
			}
			node.receiveTx(tx)
			fmt.Println("[!] Sending it to the peers anyway, so they can reject it too")
			node.broadcastTx(tx)

		case "help":
			printHelp()

		case "exit":
			return

		default:
			fmt.Println("[-] Unknown command:", line)
			fmt.Println("[*] Type help for the list of commands")
		}
	}
	err = scanner.Err()
	if err != nil {
		log.Fatal(err)
	}
}

func printHelp() {
	fmt.Println("[*] Commands:")
	fmt.Println("    send <address> <amount> [--fee N]     pay <amount> to <address>, change comes back to you")
	fmt.Println("    mine                                  mine a block with the mempool txs + coinbase")
	fmt.Println("    balance [address]                     confirmed balance (default: this node)")
	fmt.Println("    utxos                                 the confirmed UTXO set")
	fmt.Println("    mempool                               unconfirmed transactions")
	fmt.Println("    chain                                 this node's chain")
	fmt.Println("    address                               this node's address")
	fmt.Println("    doublespend <address>                 demo: re-spend the inputs of the last send")
	fmt.Println("    badsig <address> <amount> [--fee N]   demo: tx with an invalid signature")
	fmt.Println("    exit                                  stop the node")
}
