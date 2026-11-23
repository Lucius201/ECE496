# AI Usage Log

ECE 496C / 519C Assignment 2: UTXO Currency & Mempool Management (Go implementation)

**AI's contribution.** I used Claude (Anthropic) as a coding assistant. For Assignment 2 it wrote the
new code on top of my Assignment 1 codebase: the transaction types and txid serialization
(`transaction.go`), the 4 transaction checks, the block transaction checks and the UTXO set update
(`utxo.go`), coin selection, signing, change outputs and the double-spend / bad-signature demos
(`wallet.go`), the mempool, coinbase, mining and broadcasting changes in `node.go`, the `POST /tx`
endpoint, the new CLI commands, the per-node keypair files, the unit tests (`utxo_test.go`) and the
README. It also explained the design decisions: why the scriptSig is left out of the txid, why block
transactions are checked against the UTXO set from before the block, why the coinbase carries the
block height, and how a mempool transaction that conflicts with a new block gets dropped.

**My contribution.** I wrote the Assignment 1 codebase that this assignment extends: the vanity
address generation (secp256k1, Hash160, Base58Check), the keypair files, the block structure and
hashing, PoW mining, the HTTP networking between the 3 nodes and the 4 block checks. For
Assignment 2 I gave the AI the assignment specification and asked it to keep the code style and
file layout of Assignment 1. I compiled and tested the code myself, ran the happy path and the
rejection demos on 3 nodes, and went through every function so I can explain how each part of the
spec is implemented.
