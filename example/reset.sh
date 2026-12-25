#!/bin/sh
# Restore example/ to its initial state (older installed revision + tracked lock).
set -eu
DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
mkdir -p "$DIR/.agents/skills/hello-skill"
cat > "$DIR/.agents/skills/hello-skill/SKILL.md" <<'EOF'
---
name: hello-skill
description: Installed example skill (older revision)
---

# hello-skill

Say hello when the agent starts.
EOF
cat > "$DIR/skills-lock.json" <<'EOF'
{
  "version": 2,
  "skills": {
    "hello-skill": {
      "source": "./sources/hello-skill",
      "sourceType": "local",
      "computedHash": "529c4ccfdf01c373d126e3baa7143efea1cf0b293d93b00e2ec3b9c626d68ae8",
      "skillName": "hello-skill",
      "installMode": "symlink"
    }
  }
}
EOF
echo "Restored example/ to its initial state."
