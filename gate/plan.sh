#!/bin/sh
#   sh gate/plan.sh <shard> <shards>
#
# plan.yml's one command: of the bundles the ledger has no line for, those of this shard are planned and their digest
# lines printed; no tag is made and no line recorded (gate/release-tags.sh --plan-only).
exec sh gate/release-tags.sh --plan-only --shard "$1" "$2"
