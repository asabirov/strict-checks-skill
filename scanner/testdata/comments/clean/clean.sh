#!/usr/bin/env bash

# Copyright 2026 Example Authors
# SPDX-License-Identifier: Apache-2.0

# Why: the provider needs one request per batch.
set -euo pipefail

read -r -d '' help <<'EOF' || true
# not a comment
EOF

echo "start
# not a comment
end"
