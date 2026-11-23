# ECE 496C / 519C Assignment 2: UTXO Currency & Mempool in Go

A small UTXO-based cryptocurrency on top of the Assignment 1 blockchain: signed transactions,
a mempool, coinbase rewards (50 + fees) and 3 nodes that talk over HTTP. The chain starts with no
coins; every coin comes from mining.

## Setup

Needs Go 1.27 or newer.

```
go mod download
```

## Run the 3 nodes

Open 3 terminals in this folder and run one command in each:

```
go run . --config node1.json --difficulty 4
go run . --config node2.json --difficulty 4
go run . --config node3.json --difficulty 4
```

Start all 3 nodes before sending or mining. Chain, UTXO set and mempool are kept in memory only,
so restarting a node resets it to the genesis block.

| Node  | Port | Keypair file    | Address                                                    |
| ----- | ---- | --------------- | ---------------------------------------------------------- |
| Node1 | 8001 | `keypair.json`  | `1LUCJAyam1a4MYxzTty148eF3j7QZMHDQb` (vanity prefix `LUC`) |
| Node2 | 8002 | `keypair2.json` | `1C6qcmMzKPvpV3CpRDCSqBipVE9RdGvmpx`                       |
| Node3 | 8003 | `keypair3.json` | `1869h1gqD7gBw7JdFRYm85pngvc51xD41x`                       |

If a keypair file is missing, the node creates it on startup (Node1 searches for the vanity prefix,
Node2 and Node3 use a random key).

| Flag              | Default      | Meaning                                                     |
| ----------------- | ------------ | ----------------------------------------------------------- |
| `--config`        | `node1.json` | Node config                                                 |
| `--vanity-prefix` | `LUC`        | 3 letters that characters 2-4 of Node1's address must match |
| `--difficulty`    | `4`          | Number of leading hex zeros a block hash needs (1-8)        |

Node config (`node1.json`):

```json
{
    "node_id": "Node1",
    "port": 8001,
    "peers": ["http://127.0.0.1:8002", "http://127.0.0.1:8003"],
    "keypair": "keypair.json",
    "vanity": true
}
```

## Commands (type into a node's terminal)

| Command                               | What it does                                                                                      |
| ------------------------------------- | ------------------------------------------------------------------------------------------------- |
| `send <address> <amount> [--fee N]`   | Pay `amount` to `address` (fee defaults to 0). Change goes back to this node. Broadcast to peers. |
| `mine`                                | Mine a block with a coinbase and all mempool transactions, broadcast it to peers                  |
| `balance [address]`                   | Confirmed balance and UTXOs of this node (or of `address`)                                        |
| `utxos`                               | The whole confirmed UTXO set (own outputs marked `(mine)`)                                        |
| `mempool`                             | Unconfirmed transactions with inputs, outputs and fee                                             |
| `chain`                               | This node's chain with the transactions of every block                                            |
| `address`                             | This node's address                                                                               |
| `doublespend <address>`               | Demo: spend the inputs of this node's last `send` again, paying them to `address`                 |
| `badsig <address> <amount> [--fee N]` | Demo: a payment signed with the wrong key                                                         |
| `help` / `exit`                       | List the commands / stop the node                                                                 |

`doublespend` and `badsig` are checked by the own node first (rejected, reason printed) and then
sent to the peers anyway, which reject them and log the reason too.

## Example session

```
Node1> mine                                   # Block #1, coinbase 50 -> Node1
Node1> balance                                # 50
Node2> address                                # copy Node2's address
Node1> send <Node2 address> 20 --fee 1        # 20 -> Node2, 29 change -> Node1, fee 1
Node2> mempool                                # the transaction waits in every node's mempool
Node1> mine                                   # Block #2, coinbase 51 (50 + 1 fee) -> Node1
Node1> utxos                                  # same UTXO set on all 3 nodes
Node1> balance                                # 80
Node2> balance                                # 20
Node1> send <Node2 address> 5
Node1> doublespend <Node3 address>            # rejected by all nodes (double spend)
Node1> badsig <Node2 address> 5               # rejected by all nodes (invalid signature)
```

## How transactions and blocks are broadcast and received

Every node runs an HTTP server. Each node knows the other two, so a node sends its own
transactions and blocks directly to both peers; receivers do not forward them.

| Endpoint      | Body                 | Accepted | Rejected                       |
| ------------- | -------------------- | -------- | ------------------------------ |
| `POST /tx`    | a transaction (JSON) | `200`    | `409` + reason, logged by both |
| `POST /block` | a block (JSON)       | `200`    | `409` + reason, logged by both |

- `send` signs the transaction, adds it to the own mempool and POSTs it to `/tx` on every peer.
  A peer validates it and adds it to its mempool.
- `mine` puts the coinbase in front of the mempool transactions, mines the block, adds it to the
  own chain and POSTs it to `/block` on every peer. A peer validates the block and all its
  transactions, appends it, updates its UTXO set and removes the block's transactions from its
  mempool. The first valid block for a height wins.

## Serialization

### Transaction (JSON)

```json
{
  "txid": "<64 hex chars>",
  "inputs": [
    {
      "prev_txid": "<txid that created the output>",
      "output_index": 0,
      "scriptSig": { "signature": "<DER signature, hex>", "public_key": "<compressed public key, hex>" }
    }
  ],
  "outputs": [
    { "amount": 20, "scriptPubKey": { "recipient_address": "1..." } },
    { "amount": 29, "scriptPubKey": { "recipient_address": "1LUC..." } }
  ]
}
```

Amounts are positive integers. The coinbase has one input with `prev_txid` = 64 zeros,
`output_index` = 0 and `"coinbase_height": <block index>`.

### txid

SHA-256 (once, lowercase hex) of this string. The `scriptSig` is not included.

```
<inputs>|<outputs>
inputs:  prev_txid:output_index:coinbase_height   for every input, joined with ","
outputs: amount:recipient_address                 for every output, joined with ","
```

`coinbase_height` is `0` for normal inputs. Numbers are decimal. Example (coinbase of block 1):

```
0000000000000000000000000000000000000000000000000000000000000000:0:1|50:1LUCJAyam1a4MYxzTty148eF3j7QZMHDQb
```

The signature in each `scriptSig` is ECDSA (secp256k1) over the 32 raw bytes of the txid.

### Block hash

SHA-256 (once, lowercase hex) of the fields joined with `|`. The `hash` field is not included.

```
index|timestamp|prev_hash|txids|nonce|miner_address
```

Go format string: `fmt.Sprintf("%d|%s|%s|%s|%d|%s", index, timestamp, prev_hash, txids, nonce, miner_address)`

- `index` and `nonce`: decimal numbers
- `timestamp`: UTC, RFC 3339, e.g. `2026-01-01T00:00:00Z`
- `txids`: the block's txids in block order (coinbase first) as a JSON list, e.g. `["ab12...","cd34..."]`, or `[]`

Genesis block (hardcoded, same on every node, no transactions):

```
input: 0|2026-01-01T00:00:00Z|0000000000000000000000000000000000000000000000000000000000000000|[]|0|GENESIS
hash:  f5b6744df99b60160d7b8ac0892db664e88179f33b2f7574eff011f9175891ba
```

## Tests

```
go test -v
```
