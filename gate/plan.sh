#!/bin/sh
# plan.yml's one check: every bundle the ledger has no line for is planned and its digest line printed; no tag is
# made and no line recorded (gate/release-tags.sh --plan-only).
exec sh gate/release-tags.sh --plan-only
