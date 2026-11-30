#!/usr/bin/env bash
#
# Runs `validate` on every example under examples/, against a local build of the
# provider. See scripts/README.md.
#
# Usage: scripts/validate-examples.sh [terraform|tofu]

set -euo pipefail

cli="${1:-terraform}"
repo="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Example files we don't validate. Keep the reason next to each.
skip=(
  # The "before" side of the v7 migration guide is v6 config, so it can't
  # validate against this provider.
  'examples/guides/migrating-to-v7/*-before.tf'
)

is_skipped() {
  local pattern
  for pattern in "${skip[@]}"; do
    # shellcheck disable=SC2053 # match the pattern as a glob
    [[ "$1" == $pattern ]] && return 0
  done
  return 1
}

echo "Building the provider"
(cd "$repo" && go build -o "$work/bin/terraform-provider-incident" .)

# Point both CLIs at the local build, so validate needs no registry download.
cat >"$work/cli.tfrc" <<EOF
provider_installation {
  dev_overrides {
    "registry.terraform.io/incident-io/incident" = "$work/bin"
    "registry.opentofu.org/incident-io/incident" = "$work/bin"
  }
  direct {}
}
EOF
export TF_CLI_CONFIG_FILE="$work/cli.tfrc"

passed=0
skipped=0
failed=0
failures=""

cd "$repo"
while IFS= read -r example; do
  if is_skipped "$example"; then
    echo "SKIP $example"
    skipped=$((skipped + 1))
    continue
  fi

  dir="$(dirname "$example")"
  module="$work/modules/${example//\//_}"
  mkdir -p "$module"

  # Validate each example on its own, as the docs show it. Many examples in one
  # directory reuse the same resource names, so they can't share a module.
  cp "$example" "$module/main.tf"

  # fixtures.tf declares what the examples refer to but don't define, such as a
  # schedule from another page, and the docs don't pick it up. Other files, such
  # as JSON an example reads with file(), come along too.
  for file in "$dir"/*; do
    case "$file" in
      */fixtures.tf) ;;
      *.tf | *.sh) continue ;;
    esac
    if [[ -f "$file" ]]; then cp "$file" "$module/"; fi
  done

  if ! grep -qs required_providers "$module"/*.tf; then
    cat >"$module/versions.tf" <<EOF
terraform {
  required_providers {
    incident = {
      source = "incident-io/incident"
    }
  }
}
EOF
  fi

  if output="$(cd "$module" && "$cli" validate -no-color 2>&1)"; then
    passed=$((passed + 1))
  else
    echo "FAIL $example"
    echo "$output" | sed 's/^/    /'
    failed=$((failed + 1))
    failures+="  $example"$'\n'
  fi
done < <(find examples -name '*.tf' ! -name fixtures.tf | sort)

echo
echo "$passed passed, $failed failed, $skipped skipped ($("$cli" version | head -1))"

if ((failed > 0)); then
  printf '%s' "$failures"
  exit 1
fi
